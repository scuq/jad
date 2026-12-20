// Package auth holds the login tickets and the sessions of the web
// interface, and the rate limiter of the password login (ADR-005).
//
// The store keeps the SHA-256 hash of each ticket and token, not the value,
// and only in memory: a restart of the daemon ends all sessions.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

const (
	// CookieName has the prefix __Host-: the browser refuses the cookie
	// unless it is Secure, has the path /, and has no domain.
	CookieName = "__Host-jad"
	// TicketLifetime is the time in which the browser must redeem a ticket.
	TicketLifetime = 60 * time.Second
	// SessionLifetime is the time for which a session is valid.
	SessionLifetime = 12 * time.Hour
	// maxEntries limits the tickets and the sessions. A full table loses
	// its oldest entry.
	maxEntries = 1000
)

type hash = [32]byte

// Owner is the user of a session of the gateway (ADR-019). A session of a
// daemon has the zero Owner.
type Owner struct {
	UID  int
	User string
}

// Session is one login of a browser.
type Session struct {
	Expires time.Time
	Owner   Owner
	done    chan struct{}
	once    sync.Once
}

// Done is closed when the session ends before Expires: by a logout, by a
// full table, or when the store closes.
func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) end() { s.once.Do(func() { close(s.done) }) }

// Permanent returns a session that never ends, for the requests that the
// gateway sends over the link of a daemon: the gateway checked the session
// of the browser.
func Permanent() *Session {
	return &Session{Expires: time.Now().AddDate(100, 0, 0), done: make(chan struct{})}
}

type ticket struct {
	expires time.Time
	owner   Owner
}

// Store holds the tickets and the sessions.
type Store struct {
	now func() time.Time

	mu       sync.Mutex
	tickets  map[hash]ticket
	sessions map[hash]*Session
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{now: time.Now, tickets: map[hash]ticket{}, sessions: map[hash]*Session{}}
}

// Ticket returns a new one-time ticket.
func (st *Store) Ticket() string { return st.TicketFor(Owner{}) }

// TicketFor returns a new one-time ticket for a session of owner.
func (st *Store) TicketFor(owner Owner) string {
	t := secret()
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	var oldest hash
	var oldestAt time.Time
	for k, tk := range st.tickets {
		if !tk.expires.After(now) {
			delete(st.tickets, k)
		} else if oldestAt.IsZero() || tk.expires.Before(oldestAt) {
			oldest, oldestAt = k, tk.expires
		}
	}
	if len(st.tickets) >= maxEntries {
		delete(st.tickets, oldest)
	}
	st.tickets[sum(t)] = ticket{expires: now.Add(TicketLifetime), owner: owner}
	return t
}

// Redeem uses a ticket one time and returns the token of a new session. It
// reports false if the ticket is unknown, used, or expired.
func (st *Store) Redeem(ticket string) (string, bool) {
	k := sum(ticket)
	st.mu.Lock()
	tk, ok := st.tickets[k]
	delete(st.tickets, k)
	st.mu.Unlock()
	if !ok || !tk.expires.After(st.now()) {
		return "", false
	}
	return st.NewSessionFor(tk.owner), true
}

// NewSession returns the token of a new session.
func (st *Store) NewSession() string { return st.NewSessionFor(Owner{}) }

// NewSessionFor returns the token of a new session of owner.
func (st *Store) NewSessionFor(owner Owner) string {
	t := secret()
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	var oldest hash
	var oldestSession *Session
	for k, s := range st.sessions {
		if !s.Expires.After(now) {
			s.end()
			delete(st.sessions, k)
		} else if oldestSession == nil || s.Expires.Before(oldestSession.Expires) {
			oldest, oldestSession = k, s
		}
	}
	if len(st.sessions) >= maxEntries {
		oldestSession.end()
		delete(st.sessions, oldest)
	}
	st.sessions[sum(t)] = &Session{Expires: now.Add(SessionLifetime), Owner: owner, done: make(chan struct{})}
	return t
}

// Lookup returns the session that the cookie of r names.
func (st *Store) Lookup(r *http.Request) (*Session, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return nil, false
	}
	k := sum(c.Value)
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.sessions[k]
	if !ok {
		return nil, false
	}
	if !s.Expires.After(st.now()) {
		s.end()
		delete(st.sessions, k)
		return nil, false
	}
	return s, true
}

// Remove ends the session that the cookie of r names.
func (st *Store) Remove(r *http.Request) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return
	}
	k := sum(c.Value)
	st.mu.Lock()
	defer st.mu.Unlock()
	if s, ok := st.sessions[k]; ok {
		s.end()
		delete(st.sessions, k)
	}
}

// Close ends all sessions and drops all tickets.
func (st *Store) Close() {
	st.mu.Lock()
	defer st.mu.Unlock()
	for k, s := range st.sessions {
		s.end()
		delete(st.sessions, k)
	}
	clear(st.tickets)
}

// SetCookie sets the session cookie. It has no Max-Age: the browser drops
// it when it closes, and the server limits the time.
func SetCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

// ClearCookie removes the session cookie from the browser.
func ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

// secret returns 32 random bytes as 64 hexadecimal characters.
func secret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails: the runtime stops the process instead
	return hex.EncodeToString(b)
}

func sum(s string) hash { return sha256.Sum256([]byte(s)) }

// Limiter counts failed password logins. All logins come from loopback for
// one user, so it has one counter.
type Limiter struct {
	Free   int           // failures with no block
	First  time.Duration // the first block; each more failure doubles it
	Max    time.Duration // the longest block
	Forget time.Duration // a counter with no failure for this time starts again
	now    func() time.Time

	mu       sync.Mutex
	failures int
	last     time.Time
	until    time.Time
}

// NewLimiter returns the limits of ADR-005: 5 free failures, then a block
// of 30 seconds that doubles up to 15 minutes.
func NewLimiter() *Limiter {
	return &Limiter{Free: 5, First: 30 * time.Second, Max: 15 * time.Minute, Forget: time.Hour, now: time.Now}
}

// Blocked returns the time until the next login can start, or 0.
func (l *Limiter) Blocked() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return max(l.until.Sub(l.now()), 0)
}

// Failed records a failed login.
func (l *Limiter) Failed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.last) > l.Forget {
		l.failures = 0
	}
	l.failures++
	l.last = now
	if over := l.failures - l.Free; over > 0 {
		block := l.Max
		if over <= 30 {
			block = min(l.First<<(over-1), l.Max)
		}
		l.until = now.Add(block)
	}
}

// Succeeded clears the counter after a login.
func (l *Limiter) Succeeded() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures, l.until = 0, time.Time{}
}

// Refusal is a login that the gateway refuses. Status is the HTTP status
// of the answer, and Text the error text for the user.
type Refusal struct {
	Status     int
	Text       string
	RetryAfter time.Duration
}

func (r *Refusal) Error() string { return r.Text }

// maxKeys limits the counters of Limiters. A full table puts each new key
// on one shared counter, so a flood of addresses cannot clear a block.
const maxKeys = 10000

// Limiters keeps one Limiter for each key: for the gateway, one for each
// address and one for each user (ADR-019).
type Limiters struct {
	New func() *Limiter

	mu       sync.Mutex
	m        map[string]*Limiter
	overflow *Limiter
}

// NewLimiters returns counters with the limits of NewLimiter.
func NewLimiters() *Limiters {
	return &Limiters{New: NewLimiter, m: map[string]*Limiter{}, overflow: NewLimiter()}
}

func (ls *Limiters) get(key string, add bool) *Limiter {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if l, ok := ls.m[key]; ok {
		return l
	}
	if !add {
		return nil
	}
	if len(ls.m) >= maxKeys {
		for k, l := range ls.m {
			if l.idle() {
				delete(ls.m, k)
			}
		}
	}
	if len(ls.m) >= maxKeys {
		return ls.overflow
	}
	l := ls.New()
	ls.m[key] = l
	return l
}

// Blocked returns the longest block of the keys, or 0.
func (ls *Limiters) Blocked(keys ...string) time.Duration {
	var d time.Duration
	for _, k := range keys {
		if l := ls.get(k, false); l != nil {
			d = max(d, l.Blocked())
		}
	}
	return max(d, ls.overflowBlocked(keys))
}

// overflowBlocked returns the block of the shared counter for the keys
// that have no counter of their own while the table is full.
func (ls *Limiters) overflowBlocked(keys []string) time.Duration {
	ls.mu.Lock()
	full := len(ls.m) >= maxKeys
	missing := false
	for _, k := range keys {
		_, ok := ls.m[k]
		missing = missing || !ok
	}
	ls.mu.Unlock()
	if full && missing {
		return ls.overflow.Blocked()
	}
	return 0
}

// Failed records a failed login for each key.
func (ls *Limiters) Failed(keys ...string) {
	for _, k := range keys {
		ls.get(k, true).Failed()
	}
}

// Succeeded clears the counter of key.
func (ls *Limiters) Succeeded(key string) {
	if l := ls.get(key, false); l != nil {
		l.Succeeded()
	}
}

// idle reports that the counter has no block and forgot its failures.
func (l *Limiter) idle() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	return !l.until.After(now) && now.Sub(l.last) > l.Forget
}

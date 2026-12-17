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
	CookieName = "__Host-aditor"
	// TicketLifetime is the time in which the browser must redeem a ticket.
	TicketLifetime = 60 * time.Second
	// SessionLifetime is the time for which a session is valid.
	SessionLifetime = 12 * time.Hour
	// maxEntries limits the tickets and the sessions. A full table loses
	// its oldest entry.
	maxEntries = 1000
)

type hash = [32]byte

// Session is one login of a browser.
type Session struct {
	Expires time.Time
	done    chan struct{}
	once    sync.Once
}

// Done is closed when the session ends before Expires: by a logout, by a
// full table, or when the store closes.
func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) end() { s.once.Do(func() { close(s.done) }) }

// Store holds the tickets and the sessions.
type Store struct {
	now func() time.Time

	mu       sync.Mutex
	tickets  map[hash]time.Time
	sessions map[hash]*Session
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{now: time.Now, tickets: map[hash]time.Time{}, sessions: map[hash]*Session{}}
}

// Ticket returns a new one-time ticket.
func (st *Store) Ticket() string {
	t := secret()
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	var oldest hash
	var oldestAt time.Time
	for k, exp := range st.tickets {
		if !exp.After(now) {
			delete(st.tickets, k)
		} else if oldestAt.IsZero() || exp.Before(oldestAt) {
			oldest, oldestAt = k, exp
		}
	}
	if len(st.tickets) >= maxEntries {
		delete(st.tickets, oldest)
	}
	st.tickets[sum(t)] = now.Add(TicketLifetime)
	return t
}

// Redeem uses a ticket one time and returns the token of a new session. It
// reports false if the ticket is unknown, used, or expired.
func (st *Store) Redeem(ticket string) (string, bool) {
	k := sum(ticket)
	st.mu.Lock()
	exp, ok := st.tickets[k]
	delete(st.tickets, k)
	st.mu.Unlock()
	if !ok || !exp.After(st.now()) {
		return "", false
	}
	return st.NewSession(), true
}

// NewSession returns the token of a new session.
func (st *Store) NewSession() string {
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
	st.sessions[sum(t)] = &Session{Expires: now.Add(SessionLifetime), done: make(chan struct{})}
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

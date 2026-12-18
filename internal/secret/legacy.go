package secret

import "crypto/rand"

// legacyAAD is the aad of a secret that aditor, the name of jad before
// ADR-012, sealed. Remove it in 1.0.0, with the other migration code.
func legacyAAD(name string) []byte { return []byte("aditor/secret/v1\x00" + name) }

// reseal decrypts an entry that aditor sealed and seals it again under the
// aad of jad, with a new nonce. It returns false when the entry does not
// decrypt as one of aditor either.
func (m *Manager) reseal(e entry) (entry, bool) {
	if len(e.Nonce) != m.aead.NonceSize() {
		return e, false
	}
	v, err := m.aead.Open(nil, e.Nonce, e.Data, legacyAAD(e.Name))
	if err != nil {
		return e, false
	}
	defer clear(v)
	nonce := make([]byte, m.aead.NonceSize())
	_, _ = rand.Read(nonce)
	e.Nonce = nonce
	e.Data = m.aead.Seal(nil, nonce, v, aad(e.Name))
	return e, true
}

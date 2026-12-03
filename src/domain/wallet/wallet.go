package wallet

import "sync"

type ChainKind string

const (
	ChainKindEVM    ChainKind = "evm"
	ChainKindSolana ChainKind = "solana"
)

type Wallet struct {
	Address    string
	Label      string
	ChainKind  ChainKind
	privateKey []byte
}

type PublicWallet struct {
	Address   string
	Label     string
	ChainKind ChainKind
}

type WalletSet struct {
	mu       sync.RWMutex
	items    []*Wallet
	byLabel  map[string]*Wallet
	byAddr   map[string]*Wallet
	failures []UnlockFailure
}

type UnlockFailure struct {
	File  string
	Label string
	Err   error
}

func New(address string, label string, kind ChainKind, privateKey []byte) *Wallet {
	key := make([]byte, len(privateKey))
	copy(key, privateKey)
	return &Wallet{
		Address:    address,
		Label:      label,
		ChainKind:  kind,
		privateKey: key,
	}
}

func NewSet(items []*Wallet, failures []UnlockFailure) *WalletSet {
	set := &WalletSet{
		items:    make([]*Wallet, 0, len(items)),
		byLabel:  make(map[string]*Wallet, len(items)),
		byAddr:   make(map[string]*Wallet, len(items)),
		failures: append([]UnlockFailure(nil), failures...),
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		set.items = append(set.items, item)
		set.byLabel[item.Label] = item
		set.byAddr[item.Address] = item
	}
	return set
}

func (w *Wallet) PrivateKeyCopy() []byte {
	if w == nil {
		return nil
	}
	key := make([]byte, len(w.privateKey))
	copy(key, w.privateKey)
	return key
}

func (w *Wallet) Public() PublicWallet {
	if w == nil {
		return PublicWallet{}
	}
	return PublicWallet{
		Address:   w.Address,
		Label:     w.Label,
		ChainKind: w.ChainKind,
	}
}

func (w *Wallet) Zeroize() {
	if w == nil {
		return
	}
	for i := range w.privateKey {
		w.privateKey[i] = 0
	}
}

func (s *WalletSet) Count() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.items)
}

func (s *WalletSet) Items() []PublicWallet {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]PublicWallet, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, item.Public())
	}
	return items
}

func (s *WalletSet) Failures() []UnlockFailure {
	if s == nil {
		return nil
	}
	return append([]UnlockFailure(nil), s.failures...)
}

// ByLabel returns the unlocked wallet matching label.
func (s *WalletSet) ByLabel(label string) *Wallet {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byLabel[label]
}

func (s *WalletSet) Zeroize() {
	if s == nil {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.items {
		item.Zeroize()
	}
}

// Add registers an unlocked wallet in the set, replacing any entry with the same label or address.
func (s *WalletSet) Add(item *Wallet) {
	if s == nil || item == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(item.Label)
	s.items = append(s.items, item)
	s.byLabel[item.Label] = item
	s.byAddr[item.Address] = item
}

// Remove zeroizes and drops the wallet with the given label. It reports whether a wallet was removed.
func (s *WalletSet) Remove(label string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.removeLocked(label)
}

func (s *WalletSet) removeLocked(label string) bool {
	target, ok := s.byLabel[label]
	if !ok {
		return false
	}
	kept := make([]*Wallet, 0, len(s.items))
	for _, item := range s.items {
		if item != target {
			kept = append(kept, item)
		}
	}
	s.items = kept
	delete(s.byLabel, target.Label)
	delete(s.byAddr, target.Address)
	target.Zeroize()
	return true
}

package router

import (
	"sort"
	"strings"
	"sync/atomic"

	"github.com/geeyu/keyway/internal/domain"
)

// RootPathEntry is a pre-sorted root_paths claim pointing to its service.
type RootPathEntry struct {
	Prefix  string
	Service *domain.Service
}

// PrefixEntry is a pre-sorted /p/<path> entry (longest path first).
type PrefixEntry struct {
	FullPrefix string // e.g. "/p/jupyter"
	Service    *domain.Service
}

// Snapshot is an immutable point-in-time view of owner, settings, and compiled route tables.
type Snapshot struct {
	Owner       *domain.Owner
	Settings    domain.Settings
	Services    []domain.Service
	ByID        map[string]*domain.Service
	ByPrefix    []PrefixEntry   // sorted longest FullPrefix first
	ByBarePath  []PrefixEntry   // sorted longest Service.Path first
	RootPaths   []RootPathEntry // sorted longest Prefix first
	DataVersion int64
}

// Match is the result of matching a request path to a backend service.
type Match struct {
	Service       *domain.Service
	Prefix        string // e.g. "/p/jupyter" (empty for root_paths direct match)
	RemainingPath string // path forwarded to backend
	ViaRootPath   bool
}

// Router holds an atomically swapped immutable Snapshot so every request reads
// routing state with zero lock contention and zero allocations.
type Router struct {
	snap atomic.Pointer[Snapshot]
}

// New creates an empty Router ready for Replace().
func New() *Router {
	r := &Router{}
	r.snap.Store(&Snapshot{ByID: map[string]*domain.Service{}})
	return r
}

// Snapshot returns the current immutable snapshot.
func (r *Router) Snapshot() *Snapshot {
	return r.snap.Load()
}

// Replace compiles and atomically installs a new Snapshot.
func (r *Router) Replace(owner *domain.Owner, settings domain.Settings, services []domain.Service, dataVersion int64) *Snapshot {
	svcs := make([]domain.Service, len(services))
	copy(svcs, services)

	byID := make(map[string]*domain.Service, len(svcs))
	byPrefix := make([]PrefixEntry, 0, len(svcs))
	byBare := make([]PrefixEntry, 0, len(svcs))
	rootPaths := make([]RootPathEntry, 0)

	for i := range svcs {
		svc := &svcs[i]
		byID[svc.ID] = svc
		byPrefix = append(byPrefix, PrefixEntry{
			FullPrefix: domain.ProxyPrefix + svc.Path,
			Service:    svc,
		})
		byBare = append(byBare, PrefixEntry{
			FullPrefix: svc.Path,
			Service:    svc,
		})
		for _, rp := range svc.RootPaths {
			rootPaths = append(rootPaths, RootPathEntry{
				Prefix:  rp,
				Service: svc,
			})
		}
	}

	sort.Slice(byPrefix, func(i, j int) bool {
		if len(byPrefix[i].FullPrefix) != len(byPrefix[j].FullPrefix) {
			return len(byPrefix[i].FullPrefix) > len(byPrefix[j].FullPrefix)
		}
		return byPrefix[i].Service.ID < byPrefix[j].Service.ID
	})
	sort.Slice(byBare, func(i, j int) bool {
		if len(byBare[i].FullPrefix) != len(byBare[j].FullPrefix) {
			return len(byBare[i].FullPrefix) > len(byBare[j].FullPrefix)
		}
		return byBare[i].Service.ID < byBare[j].Service.ID
	})
	sort.Slice(rootPaths, func(i, j int) bool {
		if len(rootPaths[i].Prefix) != len(rootPaths[j].Prefix) {
			return len(rootPaths[i].Prefix) > len(rootPaths[j].Prefix)
		}
		return rootPaths[i].Service.ID < rootPaths[j].Service.ID
	})

	var ownerCopy *domain.Owner
	if owner != nil {
		cp := *owner
		ownerCopy = &cp
	}

	next := &Snapshot{
		Owner:       ownerCopy,
		Settings:    settings,
		Services:    svcs,
		ByID:        byID,
		ByPrefix:    byPrefix,
		ByBarePath:  byBare,
		RootPaths:   rootPaths,
		DataVersion: dataVersion,
	}
	r.snap.Store(next)
	return next
}

// MatchProxyPath matches a /p/<service-path>/... request using longest-prefix matching.
func (s *Snapshot) MatchProxyPath(reqPath string) *Match {
	if !strings.HasPrefix(reqPath, domain.ProxyPrefix+"/") {
		return nil
	}
	for _, entry := range s.ByPrefix {
		if pathPrefixMatch(reqPath, entry.FullPrefix) {
			rem := reqPath[len(entry.FullPrefix):]
			if rem == "" {
				rem = "/"
			}
			return &Match{
				Service:       entry.Service,
				Prefix:        entry.FullPrefix,
				RemainingPath: rem,
			}
		}
	}
	return nil
}

// MatchRootPath matches a gateway-root path against claimed root_paths (longest prefix first).
func (s *Snapshot) MatchRootPath(reqPath string) *Match {
	if reqPath == "" || reqPath == "/" || !strings.HasPrefix(reqPath, "/") {
		return nil
	}
	for _, entry := range s.RootPaths {
		if pathPrefixMatch(reqPath, entry.Prefix) {
			return &Match{
				Service:       entry.Service,
				Prefix:        "",
				RemainingPath: reqPath,
				ViaRootPath:   true,
			}
		}
	}
	return nil
}

// MatchBareService matches a bare shortcut path like /jupyter or /jupyter/lab
// so logged-in browsers can be redirected cleanly to /p/jupyter/lab.
func (s *Snapshot) MatchBareService(reqPath string) (svc *domain.Service, rest string) {
	if reqPath == "" || reqPath == "/" {
		return nil, ""
	}
	for _, entry := range s.ByBarePath {
		if pathPrefixMatch(reqPath, entry.FullPrefix) {
			return entry.Service, reqPath[len(entry.FullPrefix):]
		}
	}
	return nil, ""
}

// DefaultService returns the configured default service, or nil if unset.
func (s *Snapshot) DefaultService() *domain.Service {
	if s.Settings.DefaultServiceID == "" {
		return nil
	}
	return s.ByID[s.Settings.DefaultServiceID]
}

func pathPrefixMatch(reqPath, prefix string) bool {
	if !strings.HasPrefix(reqPath, prefix) {
		return false
	}
	rest := reqPath[len(prefix):]
	return rest == "" || rest[0] == '/'
}

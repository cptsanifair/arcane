package projects

import (
	"context"
	"fmt"
	"hash/maphash"
	"iter"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

type (
	runtimeGlobalEnvState struct {
		builtins     EnvMap // Public interpolation values, not provider secrets.
		values       EnvMap
		noInjectKeys map[string]bool
		scoped       []types.EnvVariable // Only for the projects in ProjectPaths; wins over values.
		retired      map[uint64][]retiredSecret
		retiredOrder []uint64
		updatedAt    time.Time
		unavailable  []string
		mu           sync.RWMutex
		generation   uint64
	}

	retiredSecret struct {
		size int
		hash uint64
	}
)

const (
	retiredSecretLimit = 1024
	minSecretMatch     = 6
)

var (
	runtimeGlobalEnv runtimeGlobalEnvState
	secretSeed       = maphash.MakeSeed()
)

// SetRuntimeGlobalEnv replaces the in-memory global variables (such as external
// secret provider entries) without writing them to disk. Deploys are refused
// while unavailable names secret providers whose values are missing.
func SetRuntimeGlobalEnv(vars []types.EnvVariable, unavailable []string) {
	builtins := make(EnvMap)
	values := make(EnvMap, len(vars))
	noInjectKeys := make(map[string]bool)
	var scoped []types.EnvVariable
	for _, entry := range vars {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			continue
		}
		if entry.Builtin {
			builtins[key] = entry.Value
			continue
		}
		if len(entry.ProjectPaths) > 0 {
			scoped = append(scoped, entry)
			continue
		}
		values[key] = entry.Value
		if entry.NoInject {
			noInjectKeys[key] = true
		}
	}

	runtimeGlobalEnv.mu.Lock()
	defer runtimeGlobalEnv.mu.Unlock()
	// Periodic re-syncs resend the same set; leaving the generation alone keeps cached compose projects valid.
	if runtimeGlobalEnv.generation > 0 && maps.Equal(runtimeGlobalEnv.builtins, builtins) && maps.Equal(runtimeGlobalEnv.values, values) &&
		maps.Equal(runtimeGlobalEnv.noInjectKeys, noInjectKeys) && slices.EqualFunc(runtimeGlobalEnv.scoped, scoped, sameScopedVariable) && slices.Equal(runtimeGlobalEnv.unavailable, unavailable) {
		return
	}
	current := slices.Collect(maps.Values(values))
	for _, entry := range scoped {
		current = append(current, entry.Value)
	}
	slices.Sort(current)
	for _, old := range runtimeGlobalEnv.secrets() {
		if _, found := slices.BinarySearch(current, old); len(old) >= minSecretMatch && !found {
			runtimeGlobalEnv.retire(old)
		}
	}
	runtimeGlobalEnv.builtins = builtins
	runtimeGlobalEnv.values = values
	runtimeGlobalEnv.noInjectKeys = noInjectKeys
	runtimeGlobalEnv.scoped = scoped
	runtimeGlobalEnv.unavailable = unavailable
	runtimeGlobalEnv.updatedAt = time.Now()
	runtimeGlobalEnv.generation++
}

func sameScopedVariable(a, b types.EnvVariable) bool {
	return a.Key == b.Key && a.Value == b.Value && a.NoInject == b.NoInject && slices.Equal(a.ProjectPaths, b.ProjectPaths)
}

func (state *runtimeGlobalEnvState) secrets() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for key, value := range state.values {
			if !yield(key, value) {
				return
			}
		}
		for _, entry := range state.scoped {
			if !yield(entry.Key, entry.Value) {
				return
			}
		}
	}
}

// Keep only fingerprints of recent secrets so running containers stay marked after rotation.
// Index by prefix to find secrets embedded in larger values without retaining plaintext.
func (state *runtimeGlobalEnvState) retire(value string) {
	if state.retired == nil {
		state.retired = make(map[uint64][]retiredSecret)
	}
	if len(state.retiredOrder) == retiredSecretLimit {
		oldest := state.retiredOrder[0]
		state.retiredOrder = state.retiredOrder[1:]
		if bucket := state.retired[oldest]; len(bucket) > 1 {
			state.retired[oldest] = bucket[1:]
		} else {
			delete(state.retired, oldest)
		}
	}

	prefix := maphash.String(secretSeed, value[:minSecretMatch])
	state.retired[prefix] = append(state.retired[prefix], retiredSecret{ //exhaustruct:enforce
		size: len(value),
		hash: maphash.String(secretSeed, value),
	})
	state.retiredOrder = append(state.retiredOrder, prefix)
}

// mergeRuntimeGlobalEnv leaves out variables scoped to projects other than the one in workdir.
func mergeRuntimeGlobalEnv(ctx context.Context, workdir string, envMap, injectionVars EnvMap) {
	if commit := kit.As(ctx.Value(GitCommitKey{}), ""); commit != "" {
		envMap["ARCANE_GIT_COMMIT"] = commit
	}

	runtimeGlobalEnv.mu.RLock()
	defer runtimeGlobalEnv.mu.RUnlock()

	maps.Copy(envMap, runtimeGlobalEnv.builtins)
	for key, value := range runtimeGlobalEnv.values {
		envMap[key] = value
		if injectionVars != nil && !runtimeGlobalEnv.noInjectKeys[key] {
			injectionVars[key] = value
		}
	}
	projectPath := filepath.Clean(workdir)
	for _, entry := range runtimeGlobalEnv.scoped {
		if !slices.Contains(entry.ProjectPaths, projectPath) {
			continue
		}
		envMap[entry.Key] = entry.Value
		switch {
		case injectionVars == nil:
		case entry.NoInject:
			delete(injectionVars, entry.Key)
		default:
			injectionVars[entry.Key] = entry.Value
		}
	}
}

func runtimeGlobalEnvStamp() (uint64, time.Time) {
	runtimeGlobalEnv.mu.RLock()
	defer runtimeGlobalEnv.mu.RUnlock()
	return runtimeGlobalEnv.generation, runtimeGlobalEnv.updatedAt
}

// RuntimeGlobalEnvKeys returns the keys of KEY=VALUE entries that carry a current or recently retired secret.
func RuntimeGlobalEnvKeys(env []string) []string {
	runtimeGlobalEnv.mu.RLock()
	defer runtimeGlobalEnv.mu.RUnlock()

	var keys []string
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		if runtimeGlobalEnvCarries(key, value) {
			keys = append(keys, key)
		}
	}
	return keys
}

// runtimeGlobalEnvCarries needs the caller to hold the read lock.
func runtimeGlobalEnvCarries(key, value string) bool {
	// Short values such as "true" only match by key.
	for name, secret := range runtimeGlobalEnv.secrets() {
		if name == key || len(secret) >= minSecretMatch && strings.Contains(value, secret) {
			return true
		}
	}
	if len(runtimeGlobalEnv.retired) == 0 {
		return false
	}
	for len(value) >= minSecretMatch {
		prefix := maphash.String(secretSeed, value[:minSecretMatch])
		for _, secret := range runtimeGlobalEnv.retired[prefix] {
			if len(value) >= secret.size && maphash.String(secretSeed, value[:secret.size]) == secret.hash {
				return true
			}
		}
		value = value[1:]
	}
	return false
}

// RequireRuntimeGlobalEnv stops a deploy that would substitute empty values for missing secret provider entries.
func RequireRuntimeGlobalEnv() error {
	runtimeGlobalEnv.mu.RLock()
	defer runtimeGlobalEnv.mu.RUnlock()
	if len(runtimeGlobalEnv.unavailable) == 0 {
		return nil
	}
	return common.Classify(common.ErrUnavailable, fmt.Errorf(
		"deploy refused because secret provider values are not loaded (%s); check the providers and retry",
		strings.Join(runtimeGlobalEnv.unavailable, ", "),
	))
}

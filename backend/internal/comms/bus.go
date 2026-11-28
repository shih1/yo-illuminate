package comms

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

var busMu sync.Mutex

func DefaultSwarmsDir() string {
	return s1.AppPaths.SwarmsDir
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func sanitizeSwarmID(id string) string {
	s := strings.TrimSpace(id)
	if s == "" {
		return "default"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

func busPath(swarmsDir, swarmID string) string {
	return filepath.Join(swarmsDir, sanitizeSwarmID(swarmID), "bus.jsonl")
}

// Send appends a message to ~/.illuminate/swarms/<swarm-id>/bus.jsonl.
func Send(swarmsDir, swarmID, from, to, kind, body string, artifacts []string) (types.SwarmMessage, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return types.SwarmMessage{}, errors.New("message body is required")
	}
	sid := sanitizeSwarmID(swarmID)
	from = strings.TrimSpace(from)
	if from == "" {
		from = "agent"
	}
	to = strings.TrimSpace(to)
	if to == "" {
		to = "all"
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "note"
	}

	now := time.Now().UTC()
	msg := types.SwarmMessage{
		ID:        fmt.Sprintf("msg-%d-%s", now.UnixMilli(), randomHex(3)),
		SwarmID:   sid,
		From:      from,
		To:        to,
		Kind:      kind,
		Body:      body,
		Artifacts: artifacts,
		Timestamp: now.Format(time.RFC3339),
	}

	line, err := json.Marshal(msg)
	if err != nil {
		return types.SwarmMessage{}, err
	}

	p := busPath(swarmsDir, sid)
	busMu.Lock()
	defer busMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return types.SwarmMessage{}, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return types.SwarmMessage{}, err
	}
	defer f.Close()

	if _, err := f.Write(append(line, '\n')); err != nil {
		return types.SwarmMessage{}, err
	}
	return msg, nil
}

// Read returns messages for a swarm, optionally filtered by recipient or limited to the last N messages.
func Read(swarmsDir, swarmID, toFilter string, limit int) ([]types.SwarmMessage, error) {
	p := busPath(swarmsDir, swarmID)
	busMu.Lock()
	defer busMu.Unlock()

	f, err := os.Open(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []types.SwarmMessage{}, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []types.SwarmMessage
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 32*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var m types.SwarmMessage
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		if toFilter != "" && m.To != "all" && m.To != toFilter {
			continue
		}
		out = append(out, m)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	if out == nil {
		out = []types.SwarmMessage{}
	}
	return out, nil
}

// ListRecentAcrossSwarms returns the most recent N messages across all swarm buses (newest last).
func ListRecentAcrossSwarms(swarmsDir string, limit int) []types.SwarmMessage {
	entries, err := os.ReadDir(swarmsDir)
	if err != nil {
		return []types.SwarmMessage{}
	}
	var all []types.SwarmMessage
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		msgs, err := Read(swarmsDir, e.Name(), "", 0)
		if err != nil {
			continue
		}
		all = append(all, msgs...)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].Timestamp < all[j].Timestamp
	})
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	if all == nil {
		return []types.SwarmMessage{}
	}
	return all
}

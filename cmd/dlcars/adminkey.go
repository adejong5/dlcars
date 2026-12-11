package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/adejong5/dlcars/internal/config"
)

// adminKeyName is the file, beside the paired consoles, that keeps the
// admin key the server made for itself.
const adminKeyName = "admin-key"

// ensureAdminKey gives a server that pairs consoles, with no ADMIN_KEY set
// and no Home Assistant sidebar to approve them in, an admin key of its
// own: the one it made before, or a new one, saved beside the paired
// consoles (decisions/0014). The key itself is never logged, only the
// file it is in: logs are kept and shipped where the file isn't.
func ensureAdminKey(cfg *config.Config, log *slog.Logger) error {
	if !cfg.Pairing || cfg.IngressAddr != "" || cfg.AdminKey != "" {
		return nil
	}
	file := filepath.Join(filepath.Dir(cfg.DevicesPath), adminKeyName)
	data, err := os.ReadFile(file)
	switch {
	case err == nil:
		key := strings.TrimSpace(string(data))
		if len(key) < minAdminKey {
			return fmt.Errorf("the admin key in %s is shorter than %d characters: delete the file for a new one, or set ADMIN_KEY", file, minAdminKey)
		}
		cfg.AdminKey = key
		log.Info("pairing consoles: sign in on the admin port, https://<this machine>:"+strconv.Itoa(cfg.AdminPort())+"/, with the admin key", "file", file)
		return nil
	case !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("read the admin key: %w", err)
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	key := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return fmt.Errorf("save the admin key: %w; make the folder writable, or set ADMIN_KEY", err)
	}
	if err := os.WriteFile(file, []byte(key+"\n"), 0o600); err != nil {
		return fmt.Errorf("save the admin key: %w; make the folder writable, or set ADMIN_KEY", err)
	}
	cfg.AdminKey = key
	log.Warn("pairing consoles: made an admin key; sign in on the admin port, https://<this machine>:"+strconv.Itoa(cfg.AdminPort())+"/, with the key in this file (in a container: sudo cat data/admin-key, beside compose.yaml)", "file", file)
	return nil
}

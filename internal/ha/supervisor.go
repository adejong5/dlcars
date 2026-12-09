package ha

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// SupervisorURL is the Supervisor's REST API inside an add-on container.
const SupervisorURL = "http://supervisor"

// AddonInfo is what the add-on learns about itself from the Supervisor.
type AddonInfo struct {
	Slug        string // e.g. "a0d7b954_dlcars": its config folder is /addon_configs/<Slug>
	ConsolePort int    // host port mapped to the server's port; 0 = not mapped
}

// SelfInfo asks the Supervisor (at base, normally SupervisorURL) about this
// add-on. port is the server's own port inside the container (8080).
func SelfInfo(ctx context.Context, base, token string, port int) (AddonInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+"/addons/self/info", nil)
	if err != nil {
		return AddonInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return AddonInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return AddonInfo{}, fmt.Errorf("supervisor: addons/self/info: %s", resp.Status)
	}
	var body struct {
		Data struct {
			Slug    string          `json:"slug"`
			Network map[string]*int `json:"network"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return AddonInfo{}, fmt.Errorf("supervisor: decode: %w", err)
	}
	info := AddonInfo{Slug: body.Data.Slug}
	if p := body.Data.Network[strconv.Itoa(port)+"/tcp"]; p != nil {
		info.ConsolePort = *p
	}
	return info, nil
}

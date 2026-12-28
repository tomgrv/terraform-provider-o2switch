package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"

	cpanelapi "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel"
)

// The SshWhitelist module is an o2switch addition to the cPanel UAPI:
// https://faq.o2switch.fr/cpanel/outils/exception-parefeu/
const moduleSSHWhitelist = "SshWhitelist"

type sshWhitelistEntry struct {
	Address    string      `json:"address"`
	Port       looseNumber `json:"port"`
	Direction  string      `json:"direction"`
	UpdateDate string      `json:"updateDate"`
}

type sshWhitelist struct {
	Count looseNumber         `json:"count"`
	IP    string              `json:"ip"`
	List  []sshWhitelistEntry `json:"list"`
}

func readSSHWhitelist(ctx context.Context, client *cpanelapi.Client) (sshWhitelist, error) {
	return callUAPI[sshWhitelist](ctx, client, http.MethodGet, moduleSSHWhitelist, "list", nil)
}

// directions returns the directions currently authorized for one address and port.
func (w sshWhitelist) directions(address string, port int64) []string {
	var directions []string
	for _, entry := range w.List {
		if sameAddress(entry.Address, address) && int64(entry.Port) == port {
			directions = append(directions, entry.Direction)
		}
	}

	return directions
}

func addSSHWhitelist(ctx context.Context, client *cpanelapi.Client, address string, port int64) error {
	_, err := callUAPI[any](ctx, client, http.MethodGet, moduleSSHWhitelist, "add", map[string]string{
		"address": address,
		"port":    strconv.FormatInt(port, 10),
	})

	return err
}

func removeSSHWhitelist(
	ctx context.Context,
	client *cpanelapi.Client,
	address string,
	port int64,
	direction string,
) error {
	_, err := callUAPI[any](ctx, client, http.MethodGet, moduleSSHWhitelist, "remove", map[string]string{
		"address":   address,
		"port":      strconv.FormatInt(port, 10),
		"direction": direction,
	})

	return err
}

func sameAddress(left, right string) bool {
	leftIP, leftErr := netip.ParseAddr(left)
	rightIP, rightErr := netip.ParseAddr(right)

	return leftErr == nil && rightErr == nil && leftIP == rightIP
}

func validateIPAddress(value string) error {
	address, err := netip.ParseAddr(value)
	if err != nil || address.String() != value {
		return fmt.Errorf("%q must be one IP address in canonical form, without a prefix length", value)
	}

	return nil
}

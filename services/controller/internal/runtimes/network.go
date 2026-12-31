package runtimes

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/ongruent/gruent/libs/engine/routing"
)

// SandboxNetworkPolicyName is the NetworkPolicy that applies to every sandbox worker.
const SandboxNetworkPolicyName = "runtime-sandbox"

// privateRanges are blocked for every sandbox: other workers, internal services, nodes and cloud metadata
// endpoints have addresses in them. 64:ff9b::/96 reaches IPv4 addresses through NAT64.
var privateRanges = []string{
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16",
	"::1/128", "64:ff9b::/96", "fc00::/7", "fe80::/10",
}

// SandboxNetwork describes the network access of sandbox workers. They accept no connections, since
// invocations reach them over NATS. They can connect to DNS, the public internet (for their channel's
// connections) and the allowed destinations.
type SandboxNetwork struct {
	allowed []destination
	denied  []netip.Prefix
}

// destination is a port of a namespace or an address range.
type destination struct {
	namespace string
	prefix    netip.Prefix
	port      int
}

// ParseSandboxNetwork reads the network settings of sandboxes, both comma-separated:
//
//   - allowed: destinations to allow in addition to the public internet, as <CIDR or address>:<port> or
//     <namespace>:<port>. The platform services that workers use belong here.
//   - denied: CIDRs to block in addition to the private ranges, e.g. public addresses of internal services.
func ParseSandboxNetwork(allowed, denied string) (*SandboxNetwork, error) {
	network := &SandboxNetwork{}
	for _, entry := range splitList(allowed) {
		parsed, err := parseDestination(entry)
		if err != nil {
			return nil, err
		}
		network.allowed = append(network.allowed, parsed)
	}
	for _, entry := range append(append([]string{}, privateRanges...), splitList(denied)...) {
		prefix, err := parsePrefix(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid denied range %q: %w", entry, err)
		}
		// Kubernetes requires exceptions to be smaller than the range they are taken from.
		if prefix.Bits() == 0 {
			return nil, fmt.Errorf("invalid denied range %q: it covers every address", entry)
		}
		network.denied = append(network.denied, prefix)
	}
	return network, nil
}

func splitList(value string) []string {
	var entries []string
	for _, entry := range strings.Split(value, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

func parseDestination(entry string) (destination, error) {
	separator := strings.LastIndex(entry, ":")
	if separator <= 0 {
		return destination{}, fmt.Errorf("invalid allowed destination %q: expected <CIDR or namespace>:<port>", entry)
	}
	host := entry[:separator]
	port, err := strconv.Atoi(entry[separator+1:])
	if err != nil || port < 1 || port > 65535 {
		return destination{}, fmt.Errorf("invalid allowed destination %q: invalid port", entry)
	}
	// Namespaces are DNS labels, so only addresses contain these characters.
	if strings.ContainsAny(host, ".:/[]") {
		prefix, err := parsePrefix(strings.Trim(host, "[]"))
		if err != nil {
			return destination{}, fmt.Errorf("invalid allowed destination %q: %w", entry, err)
		}
		return destination{prefix: prefix, port: port}, nil
	}
	return destination{namespace: host, port: port}, nil
}

// Kubernetes rejects IPv4-mapped IPv6 ranges. Connections to such addresses use IPv4.
var errMappedAddress = errors.New("use the IPv4 form of an IPv4-mapped address")

func parsePrefix(value string) (netip.Prefix, error) {
	if !strings.Contains(value, "/") {
		address, err := netip.ParseAddr(value)
		if err != nil {
			return netip.Prefix{}, err
		}
		if address.Is4In6() {
			return netip.Prefix{}, errMappedAddress
		}
		return netip.PrefixFrom(address, address.BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		return netip.Prefix{}, err
	}
	if prefix.Addr().Is4In6() {
		return netip.Prefix{}, errMappedAddress
	}
	return prefix.Masked(), nil
}

// policy returns the NetworkPolicy that selects every sandbox worker. Policies are additive, so operators can
// allow more with their own policies for the same labels.
func (n *SandboxNetwork) policy(namespace string) object {
	ports := func(port int) []object {
		return []object{{"protocol": "TCP", "port": port}, {"protocol": "UDP", "port": port}}
	}
	inNamespace := func(name string) object {
		return object{"matchLabels": object{"kubernetes.io/metadata.name": name}}
	}

	var exceptV4, exceptV6 []string
	for _, prefix := range n.denied {
		if prefix.Addr().Is4() {
			exceptV4 = append(exceptV4, prefix.String())
		} else {
			exceptV6 = append(exceptV6, prefix.String())
		}
	}
	egress := []object{
		{
			"to": []object{{
				"namespaceSelector": inNamespace("kube-system"),
				"podSelector":       object{"matchLabels": object{"k8s-app": "kube-dns"}},
			}},
			"ports": ports(53),
		},
		{
			"to": []object{
				{"ipBlock": object{"cidr": "0.0.0.0/0", "except": exceptV4}},
				{"ipBlock": object{"cidr": "::/0", "except": exceptV6}},
			},
		},
	}
	for _, allowed := range n.allowed {
		peer := object{"namespaceSelector": inNamespace(allowed.namespace)}
		if allowed.namespace == "" {
			peer = object{"ipBlock": object{"cidr": allowed.prefix.String()}}
		}
		egress = append(egress, object{"to": []object{peer}, "ports": ports(allowed.port)})
	}

	return object{
		"apiVersion": "networking.k8s.io/v1",
		"kind":       "NetworkPolicy",
		"metadata": object{
			"name":      SandboxNetworkPolicyName,
			"namespace": namespace,
			"labels":    object{LabelManagedBy: FieldManager},
		},
		"spec": object{
			"podSelector": object{"matchLabels": object{
				LabelComponent:   ComponentName,
				LabelEnvironment: routing.EnvironmentSandbox,
			}},
			// No ingress rules, so nothing can connect to a sandbox.
			"policyTypes": []string{"Ingress", "Egress"},
			"egress":      egress,
		},
	}
}

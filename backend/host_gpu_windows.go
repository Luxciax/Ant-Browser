//go:build windows

package backend

import (
	"ant-chrome/backend/internal/persona"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"
)

var (
	hostGPUVendorOnce  sync.Once
	hostGPUVendorCache string
	hostGPUNamesCache  []string
)

func detectHostGPUVendor() string {
	hostGPUVendorOnce.Do(func() {
		hostGPUVendorCache, hostGPUNamesCache = readWindowsDisplayAdapterVendor()
	})
	return hostGPUVendorCache
}

func detectHostGPUNames() []string {
	detectHostGPUVendor()
	out := make([]string, len(hostGPUNamesCache))
	copy(out, hostGPUNamesCache)
	return out
}

func readWindowsDisplayAdapterVendor() (string, []string) {
	const displayClassPath = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, displayClassPath, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return "other", nil
	}
	defer root.Close()

	subkeys, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return "other", nil
	}

	names := make([]string, 0, 4)
	bestVendor := "other"
	for _, sub := range subkeys {
		if len(sub) != 4 {
			continue
		}
		k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		desc, _, _ := k.GetStringValue("DriverDesc")
		prov, _, _ := k.GetStringValue("ProviderName")
		k.Close()
		desc = strings.TrimSpace(desc)
		prov = strings.TrimSpace(prov)
		if desc == "" && prov == "" {
			continue
		}
		if desc != "" {
			names = append(names, desc)
		}
		vendor := persona.ClassifyGPUVendor(prov, desc)
		// Prefer discrete NVIDIA/AMD over integrated Intel/other when a host has hybrid GPUs.
		if vendor == "nvidia" || vendor == "amd" {
			bestVendor = vendor
		} else if bestVendor == "other" && vendor != "other" {
			bestVendor = vendor
		}
	}
	return bestVendor, names
}

package main

import "testing"

func TestLegacyImportIsBoundToExplicitLocalStoreIdentities(t *testing.T) {
	for _, instance := range []string{"iliywstore", "jemehshop"} {
		name, prefix, err := localImportTarget("http://"+instance+".localhost", instance)
		if err != nil || name != instance || prefix == "" {
			t.Fatal(name, prefix, err)
		}
	}
	for _, pair := range [][2]string{{"https://iliywstore.ir", "iliywstore"}, {"https://jemehshop.ir", "jemehshop"}, {"http://iliywstore.localhost", "jemehshop"}, {"http://jemehshop.localhost", "iliywstore"}, {"http://another.localhost", "another"}, {"https://jemehshop.localhost", "jemehshop"}} {
		if _, _, err := localImportTarget(pair[0], pair[1]); err == nil {
			t.Fatal("unsafe import accepted", pair)
		}
	}
}

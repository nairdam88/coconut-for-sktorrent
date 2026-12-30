package server

import (
	"testing"

	"coconut/internal/settings"
	"coconut/internal/testkit"
	"coconut/internal/torrent"
)

func TestLastResort(t *testing.T) {
	few := offer{Result: torrent.Result{Name: "Film (SK) sd", Seeds: 2}}
	dead := offer{Result: torrent.Result{Name: "Film (SK)[720p]", Seeds: 0}, quality: torrent.HD720}
	good := offer{Result: torrent.Result{Name: "Film (SK)[1080p]", Seeds: 9}, quality: torrent.HD1080}
	set := settings.Defaults()
	set.MinSeeds, set.Res = 5, []string{"1080p", "720p"}
	names := func(list ...offer) (out []string) {
		left, _ := choose(list, set)
		for _, o := range left {
			out = append(out, o.Name)
		}
		return out
	}
	testkit.Want(t, names(few, dead), "[]") // off
	set.LastResort = true
	testkit.Want(t, names(few, dead), "[Film (SK) sd]")
	testkit.Want(t, names(few, good), "[Film (SK)[1080p]]") // something better: nothing gives way
	testkit.Want(t, names(dead), "[]")
	set.MinSeeds, set.Res = 0, []string{"1080p"}
	testkit.Want(t, names(dead), "[]") // nobody shares it
}

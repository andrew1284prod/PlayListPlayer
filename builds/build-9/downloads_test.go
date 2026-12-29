package main

import (
	"sync"
	"testing"
)

func newQueueTestApp() *App {
	a := &App{dlActivePriority: -1}
	a.dlCond = sync.NewCond(&a.dlMu)
	return a
}

func TestEnqueueDownloadUpgradesQueuedPrefetch(t *testing.T) {
	a := newQueueTestApp()
	a.downloads = []*dlItem{{Key: "k", Percent: 10, Retry: 2}}
	a.enqueueDownload(&dlJob{Kind: "prefetch", Key: "k", Priority: 1})
	a.enqueueDownload(&dlJob{Kind: "cache", Key: "k", Priority: 0})
	if len(a.dlJobs) != 1 || a.dlJobs[0].Priority != 0 || a.dlJobs[0].Kind != "cache" {
		t.Fatalf("dlJobs = %+v, want single priority-0 cache job", a.dlJobs)
	}
	if a.downloads[0].Retry != 0 || a.downloads[0].Percent != -1 || a.downloads[0].Done {
		t.Fatalf("item not reset: %+v", a.downloads[0])
	}
}

func TestEnqueueDownloadPreemptsPrefetchOtherKey(t *testing.T) {
	a := newQueueTestApp()
	cancelled := false
	a.dlActive, a.dlActivePriority, a.dlActiveKind = "a", 1, "prefetch"
	a.dlCancel = func() { cancelled = true }
	a.downloads = []*dlItem{
		{Key: "a", Percent: 40},
		{Key: "b", Percent: -1},
		{Key: "c", Percent: -1},
	}
	a.enqueueDownload(&dlJob{Kind: "prefetch", Key: "c", Priority: 1})
	a.enqueueDownload(&dlJob{Kind: "cache", Key: "b", Priority: 0})
	if !cancelled {
		t.Fatal("running prefetch of another key must be cancelled")
	}
	if len(a.dlJobs) != 1 || a.dlJobs[0].Key != "b" || a.dlJobs[0].Priority != 0 {
		t.Fatalf("dlJobs = %+v, want only priority-0 b", a.dlJobs)
	}
	if !a.downloads[2].Done || !a.downloads[2].Cancelled {
		t.Fatalf("dropped prefetch c should be cancelled: %+v", a.downloads[2])
	}
	if a.downloads[1].Done || a.downloads[1].Cancelled {
		t.Fatalf("requested item b must stay active: %+v", a.downloads[1])
	}
}

func TestEnqueueDownloadPreemptsPrefetchSameKey(t *testing.T) {
	a := newQueueTestApp()
	cancelled := false
	a.dlActive, a.dlActivePriority, a.dlActiveKind = "k", 1, "prefetch"
	a.dlCancel = func() { cancelled = true }
	a.downloads = []*dlItem{{Key: "k", Percent: 50, Retry: 1}}
	a.enqueueDownload(&dlJob{Kind: "cache", Key: "k", Priority: 0})
	if !cancelled {
		t.Fatal("running prefetch of the requested key must be cancelled and requeued")
	}
	if len(a.dlJobs) != 1 || a.dlJobs[0].Key != "k" || a.dlJobs[0].Priority != 0 || a.dlJobs[0].Kind != "cache" {
		t.Fatalf("dlJobs = %+v", a.dlJobs)
	}
	if a.downloads[0].Done || a.downloads[0].Cancelled || a.downloads[0].Percent != -1 {
		t.Fatalf("item must be reset, not marked skipped: %+v", a.downloads[0])
	}
}

func TestEnqueueDownloadSupersedesCacheDownload(t *testing.T) {
	a := newQueueTestApp()
	cancelled := false
	a.dlActive, a.dlActivePriority, a.dlActiveKind = "a", 0, "cache"
	a.dlCancel = func() { cancelled = true }
	a.enqueueDownload(&dlJob{Kind: "cache", Key: "b", Priority: 0})
	if !cancelled {
		t.Fatal("previous cache download must be superseded by the new one")
	}
	if len(a.dlJobs) != 1 || a.dlJobs[0].Key != "b" {
		t.Fatalf("dlJobs = %+v", a.dlJobs)
	}
}

func TestEnqueueDownloadSaveNotSupersededByCache(t *testing.T) {
	a := newQueueTestApp()
	cancelled := false
	a.dlActive, a.dlActivePriority, a.dlActiveKind = "a", 0, "save"
	a.dlCancel = func() { cancelled = true }
	a.enqueueDownload(&dlJob{Kind: "cache", Key: "b", Priority: 0})
	if cancelled {
		t.Fatal("a save job must not be cancelled by a cache request")
	}
	if len(a.dlJobs) != 1 || a.dlJobs[0].Key != "b" {
		t.Fatalf("dlJobs = %+v", a.dlJobs)
	}
}

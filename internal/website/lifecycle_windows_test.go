package website

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/chromedp/chromedp"
	"golang.org/x/sys/windows"
)

func TestBrowserProcessCleanup(t *testing.T) {
	binary := os.Getenv("MWEAVE_TEST_BROWSER")
	if binary == "" {
		t.Skip("set MWEAVE_TEST_BROWSER to run the disposable browser fixture")
	}
	options := []chromedp.ExecAllocatorOption{chromedp.Flag("disable-vivaldi", true)}

	for _, shutdown := range []string{"cancel", "disconnect"} {
		t.Run(shutdown, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			tab, closeBrowser, err := Launch(ctx, binary, options, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = closeBrowser() })
			process := chromedp.FromContext(tab).Browser.Process()
			processes := browserProcessTree(t, uint32(process.Pid))
			if shutdown == "disconnect" {
				if err := process.Kill(); err != nil {
					t.Fatal(err)
				}
				select {
				case <-tab.Done():
				case <-ctx.Done():
					t.Fatal("browser disconnect did not end the tab")
				}
			}
			cancel()
			if err := closeBrowser(); err != nil {
				t.Fatal(err)
			}
			// All descendants share the same deadline, regardless of handle order.
			exitBy := time.Now().Add(10 * time.Second)
			for pid, handle := range processes {
				remaining := max(time.Until(exitBy), 0)
				waitMillis := uint32((remaining + time.Millisecond - 1) / time.Millisecond)
				status, err := windows.WaitForSingleObject(handle, waitMillis)
				if err != nil || status != windows.WAIT_OBJECT_0 {
					t.Errorf("browser process %d still active after close: status=%d, error=%v", pid, status, err)
				}
			}
			t.Logf("verified shutdown of %d dedicated processes", len(processes))
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Launch(ctx, binary, options, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled startup: %v", err)
	}
}

func browserProcessTree(t *testing.T, root uint32) map[uint32]windows.Handle {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	children := map[uint32][]uint32{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
	}
	if err != windows.ERROR_NO_MORE_FILES {
		t.Fatal(err)
	}

	processes := map[uint32]windows.Handle{}
	queue := []uint32{root}
	for len(queue) != 0 {
		pid := queue[0]
		queue = append(queue[1:], children[pid]...)
		delete(children, pid)
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
		if err == windows.ERROR_INVALID_PARAMETER && pid != root {
			continue
		}
		if err != nil {
			t.Fatalf("open dedicated process %d: %v", pid, err)
		}
		t.Cleanup(func() { _ = windows.CloseHandle(handle) })
		processes[pid] = handle
	}
	if len(processes) < 2 {
		t.Fatal("fixture did not observe a browser descendant")
	}
	return processes
}

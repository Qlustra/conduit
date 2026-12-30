//go:build unix

package conduit_test

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type partialWriteCodec struct{}

func (partialWriteCodec) Marshal(value string) ([]byte, error)  { return []byte(value), nil }
func (partialWriteCodec) Unmarshal(data []byte) (string, error) { return string(data), nil }

func TestEnsureDirectPartialWrite(t *testing.T) {
	const childEnv = "CONDUIT_PARTIAL_WRITE_CHILD"
	if path := os.Getenv(childEnv); path != "" {
		var limit syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Skipf("file size limits unavailable: %v", err)
		}
		if limit.Max < 4 {
			t.Skip("hard file size limit is below test limit")
		}
		limit.Cur = 4
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Skipf("cannot set file size limit: %v", err)
		}
		signal.Ignore(syscall.SIGXFSZ)
		var file layout.Format[string, partialWriteCodec]
		file.ComposePath(path)
		file.Set(strings.Repeat("x", 64))
		var report layout.Report
		ctx := layout.DefaultContext()
		ctx.WritePolicy = policy.WriteDirect
		ctx.Reporter = &report
		completion, err := conduit.Ensure(&file, ctx)
		if completion != layout.CompletionIncomplete || !errors.Is(err, syscall.EFBIG) {
			t.Fatalf("Ensure = %v, %v; want incomplete and EFBIG", completion, err)
		}
		if entries := report.Entries(); len(entries) != 1 || entries[0].Result != layout.EnsureFailed || !errors.Is(entries[0].Err, syscall.EFBIG) {
			t.Fatalf("report = %+v", entries)
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() != 4 {
			t.Fatalf("partial destination = %v, %v", info, err)
		}
		if file.Observation().DiskState() != layout.DiskMissing || file.Baseline().DiskState() != layout.DiskUnknown || file.MemoryState() != layout.MemoryDirty {
			t.Fatal("failed write changed retained observation, baseline, or memory state")
		}
		return
	}
	path := filepath.Join(t.TempDir(), "partial")
	cmd := exec.Command(os.Args[0], "-test.run=^TestEnsureDirectPartialWrite$", "-test.v")
	cmd.Env = append(os.Environ(), childEnv+"="+path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, output)
	}
	if strings.Contains(string(output), "--- SKIP: TestEnsureDirectPartialWrite") {
		t.Skipf("child could not enforce file-size limit:\n%s", output)
	}
}

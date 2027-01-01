package anim_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
)

// stubArchiveSHA256 is the SHA-256 of the "tarball-stub" body served by fakeHTTP.
const stubArchiveSHA256 = "09e1e6a3390552ac55479ef40813bc123c803dd66a72b4fa31de493b1e05c577"

// stubBuildOptions accepts the fake toolchain archives instead of the pinned release checksums.
func stubBuildOptions(opts anim.BuildOptions) anim.BuildOptions {
	opts.WASISDKSHA256 = stubArchiveSHA256
	opts.WasmtimeSHA256 = stubArchiveSHA256
	return opts
}

func newPinTestService(t *testing.T, runner *fakeBuildRunner, httpClient *fakeHTTP) *anim.Service {
	t.Helper()
	return anim.New(anim.Deps{
		HomeDir:  t.TempDir(),
		Runner:   runner,
		HTTP:     httpClient,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
}

func TestBuildHyprimateRejectsArchivesThatDoNotMatchPinnedChecksums(t *testing.T) {
	t.Parallel()

	svc := newPinTestService(t, &fakeBuildRunner{createSO: true}, &fakeHTTP{})
	_, err := svc.BuildHyprimate(context.Background(), anim.BuildOptions{})
	if !errors.Is(err, anim.ErrChecksumMismatch) {
		t.Fatalf("BuildHyprimate with unpinned stub archive: err = %v, want ErrChecksumMismatch", err)
	}
}

func TestBuildHyprimateFetchesPinnedCommitByDefault(t *testing.T) {
	t.Parallel()

	runner := &fakeBuildRunner{
		createSO: true,
		hyprOut:  "Hyprland 0.57.2 built from branch main at commit 11cbc6c577b84ffb (tag: v0.57.2)\nVersion ABI string: 11cbc6c577b84ffb_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6\n",
	}
	svc := newPinTestService(t, runner, &fakeHTTP{})
	if _, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{})); err != nil {
		t.Fatalf("BuildHyprimate: %v", err)
	}
	if !hasFetchOf(runner.calls, "183a8bf42e60930ecc4934f02ac0d29c6c47da44") {
		t.Errorf("git fetch calls = %v, want the pinned hyprimate commit", runner.calls)
	}

	runner.calls = nil
	if _, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{RepoRef: "main"})); err != nil {
		t.Fatalf("BuildHyprimate with explicit ref: %v", err)
	}
	if !hasFetchOf(runner.calls, "main") {
		t.Errorf("git fetch calls = %v, want the explicit ref main", runner.calls)
	}
}

func hasFetchOf(calls [][]string, ref string) bool {
	return slices.ContainsFunc(calls, func(c []string) bool {
		return slices.Contains(c, "fetch") && c[len(c)-1] == ref
	})
}

// The patch is written against the pinned commit, so another one is built as it is.
func TestBuildHyprimatePatchesThePinnedCommitOnly(t *testing.T) {
	t.Parallel()

	for ref, patched := range map[string]bool{"": true, anim.HyprimateRef: true, "main": false} {
		runner := &fakeBuildRunner{createSO: true, hyprOut: "Hyprland 0.57.2 at commit 11cbc6c577b84ffb (tag: v0.57.2)\nVersion ABI string: abi\n"}
		svc := newPinTestService(t, runner, &fakeHTTP{})
		if _, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{RepoRef: ref})); err != nil {
			t.Fatalf("BuildHyprimate(%q): %v", ref, err)
		}
		checkout := slices.IndexFunc(runner.calls, func(c []string) bool { return slices.Contains(c, "checkout") })
		apply := slices.IndexFunc(runner.calls, func(c []string) bool { return slices.Contains(c, "apply") })
		if (apply >= 0) != patched || (patched && apply < checkout) {
			t.Errorf("ref %q: git apply is call %d after checkout %d, want patched = %t", ref, apply, checkout, patched)
		}
		// A second build meets the patched files of the first.
		if !slices.Contains(runner.calls[checkout], "--force") {
			t.Errorf("ref %q: checkout %v would stop at the patched files", ref, runner.calls[checkout])
		}
	}
}

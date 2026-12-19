package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

type retryTreePresentationKernel struct {
	*treeCostKernel
	failed atomic.Bool
}

func (k *retryTreePresentationKernel) ResolveDirectoryPresentation(ctx context.Context, rules, sharedRules json.RawMessage, pluginTypes []core.PluginDirectoryType, pluginMarks []core.PluginDirectoryMark, gitExcluded []string, caseInsensitive bool, paths []string) (core.DirectoryPresentationResult, error) {
	if slices.Contains(paths, "a/fit.R") && !k.failed.Swap(true) {
		return core.DirectoryPresentationResult{}, errors.New("failed to resolve a/fit.R")
	}
	return k.treeCostKernel.ResolveDirectoryPresentation(ctx, rules, sharedRules, pluginTypes, pluginMarks, gitExcluded, caseInsensitive, paths)
}

func TestProjectTreeRetriesPresentationWhenAnotherBranchChanges(t *testing.T) {
	root := t.TempDir()
	writeTreeFiles(t, root, "a/fit.R", "b/model.R")
	k := &retryTreePresentationKernel{treeCostKernel: &treeCostKernel{testKernel: &testKernel{Client: core.NewClient()}}}
	h := newHarness(t, k)
	p := h.openTree(t, root)
	h.treeAtRest(p)
	h.app.toggleFolder(p, p.tree.find("a"))
	h.treeAtRest(p)
	if _, ok := p.indexing.presentation["a/fit.R"]; ok || !k.failed.Load() {
		t.Fatal("the first request for a/fit.R did not fail")
	}
	h.app.toggleFolder(p, p.tree.find("b"))
	h.treeAtRest(p)
	for _, path := range []string{"a/fit.R", "b/model.R"} {
		if _, ok := p.indexing.presentation[path]; !ok {
			t.Fatalf("the next branch layout left %s without a presentation", path)
		}
	}
}

func TestProjectTreePresentationCountsCompactPathsBeforePruning(t *testing.T) {
	h, k, p := treeCostFixture(t, "a/x.R", "b/c/d/y.R")
	h.app.toggleFolder(p, p.tree.find("b"))
	h.treeAtRest(p)
	ix := &p.indexing
	for i := range presentationSlack {
		ix.presentationRequested[fmt.Sprintf("hidden/%d", i)] = struct{}{}
	}
	_, before := k.counts()
	refresh := func() {
		p.tree.markRowsDirty(p.tree.find("a"))
		h.app.refreshTreeRows(p, nil)
		h.treeAtRest(p)
	}
	refresh()
	if _, after := k.counts(); len(after) != len(before) {
		t.Fatal("the two hidden names of a compact folder caused a premature refresh")
	}
	ix.presentationRequested["hidden/extra"] = struct{}{}
	refresh()
	if _, kept := ix.presentationRequested["hidden/extra"]; kept {
		t.Fatal("unused presentation entries were not pruned")
	}
	for _, path := range []string{"a", "b", "b/c", "b/c/d", "b/c/d/y.R"} {
		if _, ok := ix.presentation[path]; !ok {
			t.Fatalf("refresh lost the presentation of %q", path)
		}
	}
}

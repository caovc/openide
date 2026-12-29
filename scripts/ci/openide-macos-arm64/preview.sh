#!/usr/bin/env bash
# Build a preview only. Signing credentials and release permissions are unnecessary.
set -euo pipefail
cd "$(dirname "$0")/../../.."
if [[ "$(uname -s)-$(uname -m)" != Darwin-arm64 ]]; then
    printf '%s\n' 'Run on Apple Silicon with a native ARM64 shell.' >&2
    exit 2
fi

# Use the same staged release Core for every desktop command, including
# the live CRAN check. The preview runner caches only this profile.
export LITHE_DESKTOP_CORE_PROFILE=release
preview_check="${1:-all}"
# The default macOS Bash may report the final line of an enclosing if.
# Keep a named check so a failed build can be identified from annotations.
trap 'printf "::error title=Apple Silicon preview::Failed during %s (preview.sh line %s).\n" "$preview_check" "$LINENO"' ERR
work="$(mktemp -d "${TMPDIR:-/tmp}/openide-preview.XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
out="$PWD/dist/desktop/preview-darwin-arm64"
mkdir -p "$out/Plugins"
# The Actions runner uses the phases as separate, bounded steps. Running
# the script without arguments still produces and verifies the full preview.
phase="${1:-all}"
case "$phase" in
    all|package|r-runtime|verify|adapter|desktop) ;;
    compile) : "${OPENIDE_PREVIEW_TEST_DIR:?Set a shared directory for the desktop test binaries}" ;;
    *) printf 'Unexpected preview phase: %s\n' "$phase" >&2; exit 2 ;;
esac
# Surface compiler locations in the checks view even when job logs expire.
# Never include raw commands, credentials or download URLs in annotations.
compile_check() {
    if "$@" 2>&1 | tee "$work/build.log"; then
        return 0
    fi
    python3 - "$work/build.log" <<'PY'
import pathlib, re, sys
lines = pathlib.Path(sys.argv[1]).read_text(errors="replace").splitlines()
reported = 0
for line in lines:
    match = re.search(r"([A-Za-z0-9_./-]+\.(?:go|m|c|rs):\d+(?::\d+)?: .+)", line)
    if not match or re.search(r"://|token|password|secret|authorization", line, re.I):
        continue
    print("::error title=OpenIDE compiler::" + match.group(1)[:450].replace("%", "%25"))
    reported += 1
    if reported == 5:
        break
PY
    return 1
}
r_version="$(node -p "require('./integrations/r/language/io.github.caovc.r/plugin.json').version")"
if [[ "$phase" == all || "$phase" == r-runtime ]]; then
    if [[ ! -x "$(brew --prefix)/opt/r/bin/R" ]]; then
        HOMEBREW_NO_AUTO_UPDATE=1 brew install --formula r
    fi
    if [[ "$phase" == r-runtime ]]; then exit 0; fi
fi
if [[ "$phase" == all || "$phase" == package ]]; then
    preview_check="AppKit menu checks"
    # Exercise the native menu arrangement without opening any document or window.
    # Test the manual ownership used by cgo as well as ARC builds.
    for mode in no-objc-arc objc-arc; do
        clang -framework AppKit "-f$mode" desktop/internal/macmenu/menu_darwin.m \
            desktop/internal/macmenu/testdata/menu_check.m -o "$work/menu-check"
        python3 - "$work/menu-check" <<'PYTHON'
import subprocess
import sys
subprocess.run([sys.argv[1]], check=True, timeout=30)
PYTHON
    done
    # Keep the packaged guide in sync with both families of desktop glyphs.
    preview_check="science file icons and icon guide"
    ./scripts/desktop/generate-desktop-file-icons.sh --science-only
    git diff --exit-code -- desktop/internal/fileicons/icons_science.go
    node scripts/desktop/science-icon-preview.mjs --check
    node scripts/desktop/science-icon-preview.mjs --html "$out/OpenIDE-Icons.html"
    preview_check="file associations (regenerate with scripts/desktop/generate-file-associations.sh)"
    ./scripts/desktop/generate-file-associations.sh --check
    preview_check="compiling and signing OpenIDE and its DMG"
    # This phase just verified the file associations on the same native host.
    compile_check ./scripts/desktop/package-desktop.sh --arch arm64 --format app,dmg --out "$work" --ad-hoc-sign \
        --skip-file-associations-check
    preview_check="application identity, version and signature"
    app="$work/OpenIDE.app"
    plist="$app/Contents/Info.plist"
    [[ "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$plist")" == io.github.caovc.openide ]]
    [[ "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$plist")" == openide ]]
    lipo "$app/Contents/MacOS/openide" -verify_arch arm64
    codesign --verify --deep --strict "$app"
    # Exercise the actual app executable on its target architecture, including
    # loading its linked native libraries, without opening a window or a project.
    version="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$plist")"
    actual="$(python3 -c 'import subprocess, sys; print(subprocess.check_output([sys.argv[1], "--version"], timeout=30, text=True).strip())' "$app/Contents/MacOS/openide")"
    manifest_version="$(sed -n 's/^version = "\([0-9.]*\)"$/\1/p' desktop/viva.toml)"
    [[ -n "$version" && "$actual" == "$version" && "$version" == "$manifest_version" ]]
    printf 'OpenIDE %s on %s\n' "$version" "$(uname -m)"
    hdiutil verify "$work"/*.dmg
    codesign --verify --strict "$work"/*.dmg
    cp "$work"/*.dmg "$out/OpenIDE-arm64.dmg"

    preview_check="bundled Ark, ACP and icon resources"
    compile_check bash integrations/agents/build.sh
    plugins="$PWD/.artifacts/integrations"
    for binary in "$plugins/r-language/io.github.caovc.r/bin/ark" \
                  "$plugins/r-language/io.github.caovc.r/bin/openide-ark-lsp" \
                  "$plugins/agents/bin/openide-acp"; do
        test -x "$binary"
        lipo "$binary" -verify_arch arm64
    done
    cp "$plugins/r-language/io.github.caovc.r-$r_version-darwin-arm64.zip" "$out/Plugins/R-Posit-Ark.zip"
    # Check the actual signed Mach-O before uploading it. A separate, working
    # ZIP alone must not pass if the application was built without its default.
    python3 - "$app/Contents/MacOS/openide" "$out/Plugins/R-Posit-Ark.zip" <<'PY'
import mmap
import pathlib
import sys

archive = pathlib.Path(sys.argv[2]).read_bytes()
with open(sys.argv[1], "rb") as binary, mmap.mmap(binary.fileno(), 0, access=mmap.ACCESS_READ) as image:
    if not archive or image.find(archive) == -1:
        sys.exit("Missing embedded R plugin in the signed application")
print("Verified that OpenIDE contains the matching R plugin archive")
PY
    cp "$plugins/agents.zip" "$out/Plugins/OpenIDE-ACP.zip"
    node scripts/desktop/science-icon-preview.mjs --check --html "$out/OpenIDE-Icons.html"
    printf '%s\n' "$version" > "$out/VERSION.txt"
    git rev-parse HEAD > "$out/COMMIT.txt"
    if [[ "$phase" == package ]]; then exit 0; fi
    # The no-argument command continues with the same checks as CI.
fi

# The verify step must use the application and ZIP built at this commit.
[[ "$(cat "$out/COMMIT.txt")" == "$(git rev-parse HEAD)" ]]
r_test_tmp="$(cd "$work" && pwd -P)"
r_bin="$(brew --prefix r)/bin"
# Exercise multibyte replies even on a runner without a login locale.
export LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8
r_library="${OPENIDE_PREVIEW_LIBRARY:-$r_test_tmp/library}"
mkdir -p "$r_library" "$r_test_tmp/console"
# The adapter and each desktop suite run from different package directories.
r_library="$(cd "$r_library" && pwd -P)"
unzip -q "$out/Plugins/R-Posit-Ark.zip" -d "$r_test_tmp/console"
if [[ "$phase" != desktop && "$phase" != compile ]]; then
    # A Cellar prefix can expose lib/libR.dylib while only lib/R contains
    # library/base/DESCRIPTION. --version bypasses runtime discovery, so exercise
    # the packaged adapter with the Homebrew launcher and no inherited R_HOME.
    # macOS aliases /var/folders to /private/var/folders. Use the same
    # physical path for document URIs and runtime-resolved definitions.
    (cd integrations/r/language && TMPDIR="$r_test_tmp" go test -count=1 -run 'TestFindMacRHome|TestMacHomebrew|TestMacREnvironment' ./...)
    real_home="$(env -u R_HOME "$r_bin/R" RHOME)"
    test -f "$real_home/library/base/DESCRIPTION"
    test -f "$real_home/lib/libR.dylib"
    printf 'Testing Ark %s with Homebrew R at %s\n' "$r_version" "$real_home"
    env -u R_HOME TMPDIR="$r_test_tmp" PATH="$r_bin:$PATH" node --test --test-name-pattern='Ark serves a real R document' \
        integrations/r/language/ark.test.mjs
    env -u R_HOME R_LIBS_USER="$r_library" "$r_bin/Rscript" --vanilla -e '
        options(timeout = 90, Ncpus = 2)
        if (!requireNamespace("jsonlite", quietly = TRUE)) {
            install.packages("jsonlite", lib = Sys.getenv("R_LIBS_USER"), repos = "https://cloud.r-project.org",
                             dependencies = FALSE, type = "source")
        }
        stopifnot(requireNamespace("jsonlite", quietly = TRUE), isTRUE(l10n_info()[["UTF-8"]]))'
    if ! (cd integrations/r/language && env -u R_HOME TMPDIR="$r_test_tmp" PATH="$r_bin:$PATH" R_LIBS_USER="$r_library" \
        OPENIDE_TEST_ARK_ADAPTER="$r_test_tmp/console/io.github.caovc.r/bin/openide-ark-lsp" \
        go test -v -count=1 -timeout=120s -run '^TestConsoleArkReattachIntegration$' .) 2>&1 | tee "$work/reattach.log"; then
        grep -E -- '--- FAIL:|\.go:[0-9]+:|^panic:' "$work/reattach.log" | head -8 |
            while IFS= read -r line; do printf '::error title=Ark adapter::%s\n' "${line//%/%25}"; done
        exit 1
    fi
    grep -q '^--- PASS: TestConsoleArkReattachIntegration ' "$work/reattach.log"
    env -u R_HOME TMPDIR="$r_test_tmp" PATH="$r_bin:$PATH" R_LIBS_USER="$r_library" \
        node --test --test-reporter=tap --test-name-pattern='DAP (in an interactive Ark console|interrupts unexpected R input|plot refresh collects|View pins local)|ordinary paused watches|Stop interrupts a paused console evaluation' \
        integrations/r/language/ark.test.mjs | tee "$work/console-debug.log"
    grep -Eq '^ok [0-9]+ - DAP in an interactive Ark console' "$work/console-debug.log"
    grep -Eq '^ok [0-9]+ - DAP interrupts unexpected R input' "$work/console-debug.log"
    grep -Eq '^ok [0-9]+ - ordinary paused watches' "$work/console-debug.log"
    grep -Eq '^ok [0-9]+ - Stop interrupts a paused console evaluation' "$work/console-debug.log"
    grep -Eq '^ok [0-9]+ - DAP plot refresh collects' "$work/console-debug.log"
    grep -Eq '^ok [0-9]+ - DAP View pins local' "$work/console-debug.log"
    env -u R_HOME TMPDIR="$r_test_tmp" PATH="$r_bin:$PATH" R_LIBS_USER="$r_library" \
        node --test --test-reporter=tap --test-name-pattern='Ark (sends only Shiny|publishes the active merged sink|askpass requests masked input)|console truncation keeps|removeObjects is limited|Rscript reads the session|variable tree expands familiar typed vectors|variable tree falls back to the same positions|object search matches the actual scalar|tableDrill displays dates and times|tableDrill budgets row names|tableDrill keeps child row names|explicit row names follow original positions|indexed matrix pages|package rows distinguish|a matching environment name|query code (preserves POSIXlt|scans wide|replays calendar|replays signed hms|compares the displayed hms|keeps standard RDS labels|searches labelled integer|restores numeric display)' integrations/r/session/session.test.mjs \
        | tee "$work/opener.log"
    grep -Eq '^ok [0-9]+ - Ark sends only Shiny.*settings$' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - Ark publishes the active merged sink.*execution$' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - Ark askpass requests masked input.*result$' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - console truncation keeps.*replies$' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - removeObjects is limited.*binding$' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - Rscript reads the session' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - variable tree expands familiar typed vectors' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - variable tree falls back to the same positions' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - object search matches the actual scalar' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - tableDrill displays dates and times' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - tableDrill budgets row names' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - tableDrill keeps child row names' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - explicit row names follow original positions' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - indexed matrix pages' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - package rows distinguish' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - a matching environment name' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code preserves POSIXlt' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code scans wide' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code replays calendar' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code replays signed hms' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code compares the displayed hms' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code keeps standard RDS labels' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code searches labelled integer' "$work/opener.log"
    grep -Eq '^ok [0-9]+ - query code restores numeric display' "$work/opener.log"
    if [[ "$phase" == adapter ]]; then exit 0; fi
fi
# Link the same immutable seed into the workbench test after the packaging
# script has cleaned its inputs. Never write into the signed application.
seed=desktop/internal/pluginservice/bundled-plugin
test ! -e "$seed.zip" && test ! -e "$seed.json" || exit 1
trap 'rm -f -- "$seed.zip" "$seed.json"; rm -rf -- "$work"' EXIT
cp "$r_test_tmp/console/io.github.caovc.r/plugin.json" "$seed.json"
cp "$out/Plugins/R-Posit-Ark.zip" "$seed.zip"
# Separate compiler resource limits from the R sessions under test. Standalone
# verification builds and runs in the same invocation. CI shares only the test
# binaries across the two steps, outside the directory uploaded to users.
checks="${OPENIDE_PREVIEW_TEST_DIR:-$work/checks}"
packages=(./internal/workbench ./internal/datasession ./internal/pluginservice)
mkdir -p "$checks"
checks="$(cd "$checks" && pwd -P)"
# Require a PASS for every named test, including the grid's native Command bindings.
preview_tests=(
    TestVisualScienceArkConsole TestVisualScienceArkEditorFirst TestVisualScienceArkInteractive
    TestScienceInteractiveArk TestScienceInteractivePreview TestScienceInteractiveNarrow
    TestScienceConsoleFindFromPrompt TestScienceConsoleFindExpandedOutput TestScienceConsoleFindWhileRAsks
    TestScienceConsoleFindScroll TestScienceConsoleFindLongLine TestOutputFindBarLayoutAndComposition
    TestArkSessionInteractiveIntegration TestArkSessionInputHelpers TestPluginReplacesArk
    TestPluginRGeneratorDependency TestScienceAutoStartLayout TestScienceAutoStartTrustAndSupersededLayout
    TestScienceArkNoFallback TestScienceArkStopDuringHandshake TestScienceArkConsoleLifecycle
    TestScienceArkRevokeDuringPreparation TestScienceConsoleArkRequest TestScienceConsoleArkPendingEnter
    TestSciencePanelsRMessagesAndClear TestSciencePanelsSASLog TestScienceRFirstExecutionWelcome
    TestArkSessionIntegration TestArkSessionInterruptIntegration TestBundledArkAdapterBrokenNeighbor
    TestBundledArkKeepsUserProvider TestBundledArkAdapterDistribution TestScienceGridCellRange
    TestScienceGridRangeRetainsOriginalFields TestScienceGridScrollWheel TestScienceGridScrollSASTies
    TestScienceGridExportAllGuarded TestScienceGridFindNavigation TestScienceGridFindLongPrefix
    TestScienceGridAggregateLargeIntegers TestScienceGridKeepKeys TestScienceGridCompareDialog
    TestScienceGridCatalogOrdinal TestScienceGridCatalogRowNames
    TestScienceHistoryFileLoad TestScienceHistoryFileToolbar TestScienceHistoryNarrowDock
    TestScienceNotebookDemoArk TestScienceNotebookKeyboardArk TestScienceNotebookSaveIME
    TestScienceNotebookMarkdownPassive TestScienceNotebookNavigation TestScienceRChunksAllShortcutScope TestScienceRChunksAllSession
    TestScienceRunAllShortcutOwners TestScienceRChunksShortcutConflicts TestScienceRScriptShortcutConflicts
    TestScienceObjectMemberArk TestScienceObjectMemberFreshAction TestScienceGridQualitySelectAllRSession TestScienceGridFindSelectColumnRSession
    TestScienceRDocumentSessionCloseDraft TestScienceRChunkInlineInterruptSession TestScienceRRenderOutputGuard
    TestScienceOperatorMultiCaret TestScienceAirScope TestScienceAirCancellation
    TestScienceGridProjectionSelection TestScienceGridDrillRSession TestScienceGridQueryPreviewRSession
    TestScienceGridTimeZoneRSession TestScienceGridProfileRangeRSession TestScienceGridRecordReadRSession
    TestScienceGridPinsHiddenAnchor TestScienceGridMissingExport TestScienceGridMissingExportLateCollision
    TestScienceGridExportOptionsRSession TestScienceGridClippedHeader TestScienceGridStatusWidths
    TestScienceQueryValuesRSession TestScienceGridWhitespaceRSession TestScienceObjectFindRecursiveOpensNestedMatches
    TestScienceRSessionTableConcurrentArk TestScienceConsoleSignatureKeepsActiveArgument TestVisualScienceConsoleSignatureArk
    TestScienceRWorkspaceFile TestScienceRWorkspacePickerGuards TestScienceRWorkspaceCatalogRecovery
    TestScienceNotebookWidgetGuards TestScienceNotebookWidgetBackground TestScienceGridCatalogRSession
    TestScienceGridSplitFilterRSession TestScienceGridStatusAtLastRow TestScienceGridStatusDisclosure
    TestScienceGridOverviewIndexedSearch TestScienceGridOverviewComposition TestScienceGridRecordIndexedSearch
    TestScienceGridMatrixRSession TestScienceGridOverviewIndexLimit TestScienceGridSplitGroups
    TestScienceGridEqualRowsKeepRSession TestScienceGridProfileRMissingSession TestScienceRChunkWidgetStale
    TestScienceGridAggregateDistributionRSession TestScienceGridMissingAcrossViews
    TestScienceGridHiddenQualityJump TestScienceGridHiddenFindRestoresSelection
    TestScienceRWorkspaceCloseAborted TestWorkspaceProtocol TestWorkspaceStream
    TestArkWorkspaceTransfer TestArkWorkspaceRejectsIndirectSecrets
    TestScienceObjectEnvArk TestScienceObjectFindInterruptArk
    TestScienceConsoleHelpArk TestScienceGridProfileSelectRSession
    TestScienceGridProfileOutliersRSession TestScienceTableTabPreviewRSession
    TestScienceTableTabPreviewRunAll TestScienceTableTabPreviewAfterEditorSwitch
    TestScienceGridPreviewRSession TestScienceGridPreviewInspectRSession
    TestVisualScienceDebugRPrintedOutput TestVisualScienceDebugREvaluateSelectionMenu
    TestDebugRBreakpointNativeNamesAndURLWhitespace TestSciencePlotPDFCaption
    TestDebugRHoverReadsOnlyTheCurrentPausedLine TestVisualScienceDebugRInlineBlockRejection
    TestVisualScienceDebugRPausedBlocks TestScienceGridScatterRSession
    TestScienceGridPreviewRelayout TestScienceGridFrequencyPrefixRSession
    TestScienceGridPreviewMenuCopy TestScienceGridScatterUI
    TestScienceGridPreviewInspectOriginal TestScienceGridFrequencyRemoteBounds
    TestScienceGridScatterProjectedAxes TestDebugRPausedFrameRejectsDebuggerCallsBeforeDispatch
    TestSciencePlotPreviewPaper TestDebugRHoverRecognizesOnlyDirectReferences
    TestScienceGridPreviewWhitespace TestScienceGridOverviewMissing
    TestScienceGridOverviewMissingCatalog TestScienceGridCopyNames
    TestScienceTablePendingSlot TestScienceTablePendingNamed
    TestScienceTablePendingParkedReport TestScienceGridPreviewCompact
    TestScienceGridPreviewNested TestScienceGridNestedCopyActions
    TestScienceGridCellAvailability TestScienceGridScatterBoundaries
    TestScienceGridScatterKeyboardPrecision TestScienceGridAggregateBarUI
    TestScienceGridAggregateBarBounds TestScienceGridAggregateBarCategories
    TestScienceGridAggregateBarRSession TestScienceGridFindStartingColumn
    TestScienceGridFindStartingColumnRSession TestScienceDebugCommandLoadsAdaptersBeforeStartingR
    TestScienceDebugCommandPreservesOtherTargets TestScienceDebugCommandWaitsForTheSameScriptAndTrust
    TestVisualScienceDebugRStartCommand TestScienceGridRecordNested
    TestScienceGridRecordNestedSummary TestScienceGridRecordNestedIdentity
    TestScienceGridRecordNestedRSession TestScienceDebugCommandFollowsTheBoundFunctionKey
    TestDebugRInspectionTimeoutClearsOnAnAdapterRefusal TestDebugRWatchSelectionUsesAnExactLocalLookup
    TestDebugRWatchSelectionRejectsUncertainBindings TestVisualScienceDebugRWatchSelection
    TestDebugRStackCopyUsesOnlyCachedProjectLocations TestScienceRSetupConfirmation
    TestScienceRSetupCancel TestScienceRSetupAfterPublication
    TestDebugRStackCopyRejectsAReplacedStopUnderTheMenu TestScienceGridRecordSearchCatalog
    TestScienceGridRecordSearchKeyboard TestScienceGridRecordSearchProjected
    TestScienceGridPreviewJump TestScienceGridPreviewJumpHidden
    TestScienceGridPreviewJumpProjected TestScienceGridCatalogLimit
    TestScienceGridRecordCompact TestDebugRReturnToSourceFromAnotherEditorAndFindAction
    TestDebugRReturnToSourceRejectsStalePressAndUnreliableLocations TestDebugRReturnToSourceCannotOvertakeAResume
    TestVisualScienceDebugRReturnToSource TestDebugRConditionSourceLinksOnlyToTheDisplayedProjectFrame
    TestScienceGridRecordCopy TestScienceGridRecordCopyGuard
    TestVisualScienceDebugRConditionFrames TestScienceGridRecordNestedNA
    TestScienceGridRecordNestedNARSession TestJSONLiteTarget
    TestJSONLitePublication TestJSONLiteLinkedHome
    TestArkDebugFrames TestArkDebugAdapterIdentity TestArkDebugBrokenReceipt TestArkDebugConsole
    TestDebugRCurrentSessionAdapter TestDebugRCurrentSessionOwnership TestDebugRDisassemblyTabFollowsTheSession
    TestVisualScienceDebugRCurrentSession TestVisualScienceDebugRCurrentSessionRerun
    TestVisualScienceDebugRCurrentSessionConsoleStop TestVisualScienceDebugRCurrentSelectionShortcut
    TestDebugRCurrentSelectionShortcut TestDebugRWatchEditNeedsExplicitSubmission
    TestDebugRWatchEditStaysOutOfLaterFrames TestDebugRWatchDraftUndoStaysInOneEdit
    TestDebugRWatchEditProtectsIMEComposition TestDebugWatchEditBlurForOtherAdapters
    TestVisualScienceDebugRWatchEditDraft TestDebugRResultTypesReuseVariableIcons
    TestDebugRResultTagsPaintOnce TestDebugRTableLocalIdentity TestDebugRTableRejectsVisibleNamespaceMask
    TestDebugRTablePages TestDebugRTableFrameReset TestVisualScienceDebugRTable
    TestScienceGridRecordPage TestScienceGridRecordPageGuard TestScienceGridRecordPageRSession
    TestScienceGridRecordPageExternal TestScienceGridRecordPageProjected
    TestScienceGridFindPage TestScienceGridFindPageGuard TestScienceGridFindPagePin
    TestScienceGridFindPageRSession TestScienceGridOrder TestScienceGridOrderSnapshot
    TestScienceGridOrderRSession TestScienceGridProfileConstant TestScienceGridProfileConstantGuards
    TestScienceGridProfileConstantRSession
    TestArkDebugInputQueue TestArkDebugInputLimit TestArkDebugCanceledInput
    TestDebugRCurrentSessionLaunchErrors TestDebugRCurrentSelectionToolbar TestDebugRCurrentSelectionMenu
    # macOS uses native menus. The window menu layout tests skip on Darwin.
    TestNativeMenuRoutesToCurrentTabAndGuardsInactiveWindows
    TestNativeMenuUsesEffectiveCharacterKeysAndCurrentLanguage TestNativeMenuRCellFocusAndNeighbors
    TestNativeMenuTracksEditorFocusAndScienceAvailability TestScienceDesktopMenuCatalog
    TestScienceGridQueryCodeErrors TestScienceGridQueryCodeErrorsRSession TestScienceGridQueryCodeCopy
    TestSciencePackageAttachmentSnapshot TestVisualScienceDebugRPlots
    TestScienceQueryTypedValues TestDebugRCurrentSelectionMenuStalePalette
    TestScienceRSessionTableDebugRefresh TestVisualScienceDebugRTableRefresh
    TestDebugRViewGuards TestDebugRViewParked TestVisualScienceDebugRView
    TestDebugRRerunReservation TestVisualScienceDebugRCurrentSessionRerunMissing
    TestDebugRStartButtonNeedsSource TestScienceQueryResizeKeepsConditionAndSortDraft
    TestSciencePlotClipboard TestSciencePlotHistoryKeys TestSciencePlotSourceToolbar
    TestSciencePlotGallery TestSciencePlotGalleryLimits TestSciencePlotThumbnailWaitsForCanvas
    TestScienceGridInteger64Bounds TestScienceGridInteger64DecimalPreview
    TestScienceGridDecimalPlacesMenu TestScienceGridAggregateInteger64MixedSelection
    TestScienceObjectsRemoveScope TestScienceObjectsRemoveSession
    TestScienceRunAllShortcutRepeat TestScienceRunningConsoleReleaseAfterExit
    TestDebugRCurrentSelectionKeyOwners TestDebugRCurrentSelectionConsole TestVisualScienceDebugRCurrentSessionToolbar
    TestDebugRConsoleDraft TestVisualScienceDebugRConsoleDraft TestScienceConsoleContinuation
    TestDebugRConsoleSuggestions TestVisualScienceDebugRConsoleSuggestions
    TestScienceGridTransposeBounds TestScienceGridTransposeLoadedSelection TestScienceGridTransposeWideRSession
    TestWidgetHistoryValidation TestProjectTreeNarrowActions TestProjectTreeMenuResize TestScienceConsoleRunPress
    TestScienceConsoleRunPressFromIndependentDebugger TestScienceConsolePressStaysWithSession
    TestDebugRConsoleLocation TestDebugRConsolePause TestVisualScienceDebugRConsolePause TestDebugRConsoleResult
    TestDebugRConsoleDraftShortcut TestDebugRConsoleExecutionDocumentSwitch TestDebugRConsoleExecutionButtons
    TestVisualScienceDebugRConsoleExecution TestDebugRExceptionFiltersAfterExit
    TestVisualScienceDebugRErrorAfterExit TestDebugRConsoleFramePicker
    TestDebugRFunctionBreakpointsFollowTheSession TestDebugRFunctionBreakpointsBeforeLaunch
    TestDebugRConsolePopupBounds TestDebugRBreakpointOverlap TestDebugROrdinaryBreakpointsNeedNoGroups
    TestVisualScienceDebugRBreakpointOverlap TestDebugRCompletionPreview TestScienceGridFindManualColumns
    TestScienceGridFindManualColumnGuards TestScienceGridFindSameColumnJump TestScienceGridFindColumnEscapeAnchor
    TestScienceGridFindContinuousColumns TestScienceGridPreviewKeyboardEdges TestScienceGridPreviewPaintWindow
    TestScienceGridPreviewPaintDrag TestScienceGridRecordContinuousBoundary TestScienceGridRecordBufferGuard
    TestScienceGridRecordBufferLimit TestScienceGridSliceCodeMenu TestScienceGridSliceCodeGuard
    TestScienceGridSliceCodeIndex TestScienceGridSliceCodeRSession TestScienceGridSliceCopy
    TestScienceGridSliceCopyBounds TestScienceGridSliceDraftFromSelection TestScienceGridSliceDraftReject
    TestScienceGridSliceMixedRanges TestScienceGridSliceKeepsAppliedPreview TestScienceGridTransposeHeaderChoices
    TestScienceGridTransposeRawTSV TestScienceHeaderFit TestVisualScienceHeaderFit TestScienceHelpExampleDraft
    TestScienceHelpExampleRSession TestScienceHelpProtectExample TestScienceHelpTopicHistoryPosition
    TestScienceHelpTopicHeldCopy TestSciencePackageInstallPress TestSciencePackageCatalogPress
    TestSciencePackageNamespaceSnapshot TestSciencePackageNamespaceRSession TestScienceQueryValuesDeselectShown
    TestScienceQueryValuesDeselectLimit TestScienceWidgetBatchHistory TestScienceWidgetHeldActions
    TestDebugRExitUsesOnlyNaturalScriptFailures TestDebugRConsoleMenuWhileResuming
    TestDebugROutputPreview TestDebugROutputCopyLimit
    TestDebugROutputCopy TestDebugROutputLeavesOtherAdaptersAlone
    TestVisualScienceDebugRConsoleOutput TestScienceGridFindRowNames
    TestScienceGridFindRowNameBounds TestScienceGridFindRowNamesAcrossColumns
    TestScienceGridFindRowNamesRSession TestScienceGridScrolledRowNameBounds
    TestScienceGridSliceExport TestScienceGridSliceExportRSession
    TestScienceGridSliceExportGuards TestScienceInstallSelected
    TestScienceInstallSelectionPress TestScienceInstallSelectionBounds
    TestScienceInstallComposition TestScienceQueryPasteFields
    TestScienceQueryPasteTypes TestScienceQueryPasteFlow
    TestScienceQueryPasteIME TestScienceQueryPasteRSession
    TestScienceRChunksPress TestScienceRChunksNarrowPress
    TestScienceRChunksInterruptPress TestScienceRExecutionPress
    TestArkObjectVectorSearch TestDebugRBreakpointAddedAfterLoad
    TestDebugRBreakpointRowActions TestDebugBreakpointOtherAdapterKeepsRowAction
    TestDebugRBreakpointJumpToBoundLine TestDebugRBreakpointHeldBoundJump
    TestDebugRBreakpointBoundJumpExpires TestVisualScienceDebugRBreakpointAfterLoad
    TestVisualScienceDebugRBoundBreakpoint TestScienceGridFindRowNamesWithoutColumns
    TestScienceGridCopySelectedRowNames TestScienceGridCopySelectedRowNamesGuards
    TestScienceGridCopySelectedRowNamesRSession TestScienceObjectFindTypedVectorArk
    TestScienceQueryPasteHeldAdd TestScienceRChunksBelowLookup
    TestScienceRChunksBelowSession TestScienceTableTabPreviewRunBelow
)
if [[ "$phase" != desktop || -z "${OPENIDE_PREVIEW_TEST_DIR:-}" ]]; then
    # Skip compiler optimizations only for the large headless workbench test
    # package. The signed app was built with normal release optimizations.
    preview_check="selecting the workbench preview tests"
    local_checks=scripts/ci/openide-macos-arm64
    go test "$local_checks"/test_overlay{,_test}.go
    go run "$local_checks/test_overlay.go" desktop/internal/workbench "${preview_tests[@]}" > "$work/preview-overlay.json"
    preview_check="compiling the desktop tests"
    compile_check ./scripts/desktop/desktop-go.sh test -c -p=1 -o "$checks/" \
        -overlay="$work/preview-overlay.json" -ldflags='-s -w' \
        -gcflags='github.com/caovc/openide/desktop/internal/workbench=-N -l -dwarf=false' \
        -tags 'vivahead lithevisual openide_bundled_plugin' "${packages[@]}"
    git rev-parse HEAD > "$checks/COMMIT.txt"
    if [[ "$phase" == compile ]]; then exit 0; fi
fi
[[ "$(cat "$checks/COMMIT.txt")" == "$(git rev-parse HEAD)" ]]
preview_pattern="$(IFS='|'; printf '^(%s)$' "${preview_tests[*]}")"
run_desktop_checks() {
    local package
    for package in "${packages[@]}"; do
        # Match go test's package working directory and per-package deadline.
        (cd "desktop/$package" && env -u R_HOME TMPDIR="$r_test_tmp" PATH="$r_bin:$PATH" R_LIBS_USER="$r_library" \
            OPENIDE_TEST_R=1 OPENIDE_TEST_R_PLUGIN="$r_test_tmp/console/io.github.caovc.r" \
            OPENIDE_TEST_ARK_ADAPTER="$r_test_tmp/console/io.github.caovc.r/bin/openide-ark-lsp" \
            "$checks/${package##*/}.test" -test.v -test.count=1 -test.timeout=540s -test.run="$preview_pattern") || return 1
    done
}
preview_check="running the desktop tests"
if ! run_desktop_checks 2>&1 | tee "$work/console.log"; then
    # Go's timeout panic names the running test on a separate line. Include
    # its last start and test source frames in the check summary.
    if grep -q '^panic: test timed out' "$work/console.log"; then
        awk '/^=== RUN / { test = $3 }
             /_test\.go:[0-9]+/ && /openide\/desktop\/internal\// && count++ < 6 {
                 fields = split($1, path, "/")
                 location = location " " path[fields]
             }
             END { print "::error title=Desktop test timeout::Last test " test location }' "$work/console.log"
    fi
    grep -E -- '--- FAIL:|\.go:[0-9]+:|^panic:' "$work/console.log" | head -8 |
        while IFS= read -r line; do printf '::error title=R Console::%s\n' "${line//%/%25}"; done
    exit 1
fi
missing=0
for test_name in "${preview_tests[@]}"; do
    if ! grep -q "^--- PASS: $test_name " "$work/console.log"; then
        printf '::error title=Desktop preview::Missing test result for %s\n' "$test_name"
        missing=1
    fi
done
if [[ "$missing" != 0 ]]; then exit 1; fi
printf '%s\n' '::notice title=R Console::Verified Ark prompts, masked input, streamed output, console search, interruption, completion and editor reuse on Apple Silicon.'
# Check real package discovery without requiring a mirror to be online.
# Report an offline skip separately from a successful lookup.
OPENIDE_TEST_CRAN=1 ./scripts/desktop/desktop-go.sh test -count=1 -v -run '^TestLiveCRAN$' ./internal/cranindex | tee "$work/cran.log"
if grep -q -- '^--- PASS: TestLiveCRAN ' "$work/cran.log"; then
    grep 'packages, map' "$work/cran.log" > "$out/CRAN.txt"
    count="$(sed -nE 's/^.*: ([0-9]+) packages, map.*/\1/p' "$out/CRAN.txt")"
    if [[ "$count" =~ ^[0-9]+$ ]]; then
        printf '::notice title=CRAN::Verified %s packages including ggplot2, dplyr and data.table.\n' "$count"
    fi
elif grep -q -- '^--- SKIP: TestLiveCRAN ' "$work/cran.log"; then
    printf '%s\n' 'Skipped live CRAN verification. No mirror was reachable.' > "$out/CRAN.txt"
    printf '%s\n' '::notice title=CRAN::Live check skipped because no public mirror was reachable.'
else
    printf '%s\n' 'No CRAN test result.' >&2
    exit 1
fi
if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    cat "$out/CRAN.txt" >> "$GITHUB_STEP_SUMMARY"
fi
cp docs/development/openide-jetbrains-grid-demo.R "$out/OpenIDE-Grid-Checks.R"
cp docs/development/openide-grid-demo.R "$out/OpenIDE-Grid-Demo.R"
cp docs/development/openide-session-demo.R "$out/OpenIDE-Session-Demo.R"
cp docs/development/openide-notebook-demo.ipynb "$out/OpenIDE-Notebook-Demo.ipynb"
cp docs/development/openide-report-demo.Rmd "$out/OpenIDE-Report-Demo.Rmd"
cp docs/development/openide-report-demo.qmd "$out/OpenIDE-Report-Demo.qmd"
# Run each packaged dataset in a fresh session with the same Homebrew R as Ark.
env -u R_HOME TMPDIR="$r_test_tmp" python3 - "$r_bin/Rscript" "$out/OpenIDE-Session-Demo.R" \
    "$out/OpenIDE-Grid-Demo.R" "$out/OpenIDE-Grid-Checks.R" <<'PY'
import os
import subprocess
import sys
import tempfile

for sample in sys.argv[2:]:
    with tempfile.TemporaryDirectory() as home:
        subprocess.run([sys.argv[1], "--vanilla", sample], check=True, timeout=30,
                       cwd=home, env=dict(os.environ, HOME=home, R_USER=home))
PY
cp docs/development/openide-widgets-demo.R "$out/OpenIDE-Widgets-Demo.R"
cp docs/development/openide-shiny-demo.R "$out/OpenIDE-Shiny-Demo.R"
cp docs/development/macos-arm64.md "$out/README.md"
(
    cd "$out"
    unzip -tq Plugins/R-Posit-Ark.zip
    unzip -tq Plugins/OpenIDE-ACP.zip
    shasum -a 256 OpenIDE-arm64.dmg Plugins/*.zip OpenIDE-Icons.html OpenIDE-Session-Demo.R \
        OpenIDE-Grid-Demo.R OpenIDE-Grid-Checks.R OpenIDE-Notebook-Demo.ipynb \
        OpenIDE-Report-Demo.Rmd OpenIDE-Report-Demo.qmd \
        OpenIDE-Widgets-Demo.R OpenIDE-Shiny-Demo.R \
        README.md CRAN.txt COMMIT.txt VERSION.txt > SHA256SUMS.txt
    shasum -a 256 -c SHA256SUMS.txt
)

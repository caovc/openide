package workbench

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"

	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/integrations"
)

// Only the six chosen splitter sizes travel with a layout. The last frame's
// measurements, focus, drag state and selected tabs belong to the window.
type scienceProfileSizes struct {
	Left        float32 `json:"left"`
	Right       float32 `json:"right"`
	Bottom      float32 `json:"bottom"`
	LeftLower   float32 `json:"leftLower"`
	RightLower  float32 `json:"rightLower"`
	BottomShare float32 `json:"bottomShare"`
}

type scienceProfileRecord struct {
	Layout chromeLayoutFields  `json:"layout"`
	Sizes  scienceProfileSizes `json:"sizes"`
}

func scienceSizesFor(l *layoutState) scienceProfileSizes {
	return scienceProfileSizes{
		Left: l.left, Right: l.right, Bottom: l.bottom,
		LeftLower: l.leftLower, RightLower: l.rightLower, BottomShare: l.bottomShare,
	}
}

func (r scienceProfileRecord) applySizes(l *layoutState) {
	// Leave room for large multi-monitor desktops but reject corrupt sizes.
	// A zero bottom height is the shell's automatic, proportional height.
	size := func(value, minimum, fallback float32) float32 {
		if value >= minimum && value <= 65536 {
			return value
		}
		return fallback
	}
	defaults := newLayoutState()
	s := r.Sizes
	l.left = size(s.Left, shellPanelMin, defaults.left)
	l.right = size(s.Right, shellPanelMin, defaults.right)
	l.bottom = size(s.Bottom, shellPanelHeightMin, defaults.bottom)
	l.leftLower = size(s.LeftLower, shellPanelHeightMin, defaults.leftLower)
	l.rightLower = size(s.RightLower, shellPanelHeightMin, defaults.rightLower)
	l.bottomShare = defaults.bottomShare
	if s.BottomShare > 0 && s.BottomShare < 1 {
		l.bottomShare = s.BottomShare
	}
}

// Provider names, scripts and paths never form part of a file name.
func scienceProfileKey(provider *integrations.Provider) string {
	switch provider {
	case &integrations.R:
		return "r"
	case &integrations.SAS:
		return "sas"
	default:
		return ""
	}
}

func (a *App) canStoreScienceProfile(p *project) bool {
	return a.store != nil && !a.documentOnly && p != nil && p == a.project &&
		!p.standalone && p.remote == nil && filepath.IsAbs(p.root)
}

func scienceProfileFile(key string) string {
	return "workbench-science-" + key + "-v1.json"
}

func scienceProfileStorageKey(provider *integrations.Provider, work string) string {
	return sciencework.StorageKey(scienceProfileKey(provider), work)
}

func (a *App) saveScienceProfileRecord(p *project, provider *integrations.Provider) bool {
	work := ""
	if p != nil {
		work = p.scienceLayout.work
	}
	key := scienceProfileStorageKey(provider, work)
	if key == "" || !a.canStoreScienceProfile(p) || a.chrome == nil || len(a.chrome.layout.Placements) == 0 {
		return false
	}
	// withAbsent omits auto-opened tools from the ordinary layout. A profile
	// keeps those currently open, in order, including any missing plugins.
	snapshot := *a.chrome
	snapshot.scienceDefaults = nil
	record := scienceProfileRecord{
		Layout: chromeLayoutFields(snapshot.withAbsent(snapshot.layout)),
		Sizes:  scienceSizesFor(&a.layout),
	}
	if err := a.store.Save(scienceProfileFile(key), record); err != nil {
		a.operationFailed("science_profile_save", documentLogError(err))
		return false
	}
	return true
}

func (a *App) readScienceProfile(name string, dest any) bool {
	found, err := a.store.Load(name, dest)
	if err == nil && found {
		err = a.store.Unread(name)
	}
	if err != nil {
		a.storedStateFailed("science_profile", err)
		return false
	}
	return found
}

func (a *App) loadScienceProfileRecord(p *project, provider *integrations.Provider) (scienceProfileRecord, bool) {
	var record scienceProfileRecord
	work := ""
	if p != nil {
		work = p.scienceLayout.work
	}
	key := scienceProfileStorageKey(provider, work)
	if key == "" || !a.canStoreScienceProfile(p) || !a.readScienceProfile(scienceProfileFile(key), &record) {
		return scienceProfileRecord{}, false
	}
	// An explicit empty open list closes all panels. A missing one must not
	// silently turn a damaged file into that choice. Core repairs catalog drift.
	if len(record.Layout.Placements) == 0 || record.Layout.Open == nil {
		a.storedStateFailed("science_profile", errors.New("incomplete science layout"))
		return scienceProfileRecord{}, false
	}
	for _, placement := range record.Layout.Placements {
		if _, ok := zoneFromCore(placement.Zone); !ok || placement.ID == "" {
			a.storedStateFailed("science_profile", errors.New("invalid science placement"))
			return scienceProfileRecord{}, false
		}
	}
	return record, true
}

// The layout itself follows the user across projects. Only a manual choice
// belongs to the local project, and opening an unconfigured project writes nothing.
type scienceProfilePreference struct {
	Profile string `json:"profile"`
	// Work is set only for the notebook preset. An empty value remains the script preset.
	Work string `json:"work,omitempty"`
}

func scienceProfilePreferenceFile(root string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return "workbench-science-project-" + hex.EncodeToString(sum[:]) + ".json"
}

func (a *App) rememberScienceProfile(p *project, provider *integrations.Provider) bool {
	key := scienceProfileKey(provider)
	if key == "" || !a.canStoreScienceProfile(p) {
		return false
	}
	choice := scienceProfilePreference{Profile: key}
	if p.scienceLayout.work != "" {
		choice.Work = sciencework.PreferenceWork(p.scienceLayout.work)
	}
	if err := a.store.Save(scienceProfilePreferenceFile(p.root), choice); err != nil {
		a.operationFailed("science_profile_preference_save", documentLogError(err))
		return false
	}
	return true
}

func (a *App) preferredScienceProfile(p *project) *integrations.Provider {
	var choice scienceProfilePreference
	if !a.canStoreScienceProfile(p) || !a.readScienceProfile(scienceProfilePreferenceFile(p.root), &choice) {
		return nil
	}
	switch choice.Profile {
	case "r":
		return &integrations.R
	case "sas":
		return &integrations.SAS
	default:
		a.storedStateFailed("science_profile", errors.New("unknown science profile"))
		return nil
	}
}

// preferredScienceWork is the project's script or notebook choice. An older
// file with no work field stays on the script preset. An unknown value is
// reported and also falls back to script, without discarding the language profile.
func (a *App) preferredScienceWork(p *project) string {
	var choice scienceProfilePreference
	if !a.canStoreScienceProfile(p) || !a.readScienceProfile(scienceProfilePreferenceFile(p.root), &choice) {
		return sciencework.Script
	}
	work, ok := sciencework.ParsePreferenceWork(choice.Work)
	if !ok {
		a.storedStateFailed("science_profile", errors.New("unknown science work preset"))
	}
	return work
}

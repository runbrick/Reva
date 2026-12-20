package gui

import (
	"context"
	"errors"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/runner"
	"github.com/vivaui/viva/ui"
)

type collectionRunnerPresets struct {
	choices []runner.Preset
	value   runner.Preset
	name    string
	err     error
	writing bool
	effect  *ui.EffectState[collectionRunnerPresetResult, struct{}]
}

type collectionRunnerPresetResult struct {
	presets    []runner.Preset
	selectedID string
}

func (a *App) loadCollectionRunnerPresets() {
	state := &a.collections.runner
	collectionID := state.collectionID
	state.presets.err = nil
	state.presets.effect = ui.NewEffect[collectionRunnerPresetResult, struct{}](func(ctx context.Context) (collectionRunnerPresetResult, error) {
		if err := ctx.Err(); err != nil {
			return collectionRunnerPresetResult{}, err
		}
		presets, err := runner.ListPresets(collectionID)
		return collectionRunnerPresetResult{presets: presets}, err
	})
}

func (a *App) writeCollectionRunnerPreset(remove bool) {
	state := &a.collections.runner
	panel := &state.presets
	if !state.open || state.job != nil || state.report.Version != 0 || panel.effect != nil || panel.choices == nil {
		return
	}
	if remove {
		if panel.value.ID == "" {
			return
		}
	} else if _, _, ready := a.validateCollectionRunTargets(); !ready {
		return
	}
	collectionID := state.collectionID
	preset := runner.Preset{
		ID: panel.value.ID, Name: panel.name, FolderID: state.folderID, EnvironmentID: state.environmentID,
		StopOnFailure: state.stopOnFailure, UseCookieSession: state.useCookieSession,
	}
	panel.err, panel.writing = nil, true
	panel.effect = ui.NewEffect[collectionRunnerPresetResult, struct{}](func(ctx context.Context) (collectionRunnerPresetResult, error) {
		if err := ctx.Err(); err != nil {
			return collectionRunnerPresetResult{}, err
		}
		if remove {
			presets, err := runner.DeletePreset(collectionID, preset.ID)
			return collectionRunnerPresetResult{presets: presets}, err
		}
		presets, id, err := runner.SavePreset(collectionID, preset)
		return collectionRunnerPresetResult{presets: presets, selectedID: id}, err
	})
}

func (a *App) declareCollectionRunnerPresets() {
	panel := &a.collections.runner.presets
	if panel.effect == nil {
		return
	}
	ui.Effect(panel.effect, struct{}{})
	result, err, ready := panel.effect.Take()
	if !ready {
		return
	}
	wasWriting := panel.writing
	panel.effect, panel.writing, panel.err = nil, false, err
	if err != nil {
		if !wasWriting {
			panel.choices = nil
		}
		return
	}
	panel.choices = append([]runner.Preset{{}}, result.presets...)
	panel.value, panel.name = runner.Preset{}, ""
	for _, preset := range result.presets {
		if preset.ID == result.selectedID {
			panel.value, panel.name = preset, preset.Name
			break
		}
	}
}

func (a *App) applyCollectionRunnerPreset() {
	state := &a.collections.runner
	panel := &state.presets
	preset := panel.value
	panel.name, panel.err = preset.Name, nil
	if preset.ID == "" {
		return
	}
	state.folderID, state.environmentID = preset.FolderID, preset.EnvironmentID
	state.stopOnFailure, state.useCookieSession = preset.StopOnFailure, preset.UseCookieSession
	state.folderUnavailable, state.environmentUnavailable = false, false
	state.dataFile, state.problem = "", collectionRunReady
	a.collectionRunnerChoices()
}

func (a *App) collectionRunnerPresetControls(labels i18n.Runner) {
	panel := &a.collections.runner.presets
	switch {
	case panel.writing:
		ui.Text(labels.WritingPresets).Muted()
		return
	case panel.effect != nil:
		ui.Text(labels.LoadingPresets).Muted()
		return
	case panel.choices == nil:
		a.collectionRunnerPresetRetry(labels, labels.PresetLoadError)
		return
	}
	control := ui.Select(&panel.value, panel.choices, func(preset runner.Preset) string {
		if preset.ID == "" {
			return labels.CustomPreset
		}
		return preset.Name
	}).FillWidth().Label(labels.Preset)
	if _, picked := control.Picked(); picked {
		ui.After(a.applyCollectionRunnerPreset)
	}
	editing := panel.value.ID != ""
	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.TextField(&panel.name, labels.PresetName, labels.PresetName).Grow(1).MinWidth(0)
		save := labels.SavePreset
		if editing {
			save = labels.UpdatePreset
		}
		if ui.Button(save).Outline().Clicked() {
			ui.After(func() { a.writeCollectionRunnerPreset(false) })
		}
		if editing && ui.Button(labels.DeletePreset).Outline().Clicked() {
			ui.After(func() { a.writeCollectionRunnerPreset(true) })
		}
	})
	var message string
	switch {
	case panel.err == nil:
		return
	case errors.Is(panel.err, runner.ErrEmptyPresetName):
		message = labels.EmptyPresetName
	case errors.Is(panel.err, runner.ErrDuplicatePresetName):
		message = labels.DuplicatePresetName
	case errors.Is(panel.err, runner.ErrPresetNotFound):
		a.collectionRunnerPresetRetry(labels, labels.PresetUnavailable)
		return
	default:
		message = labels.PresetWriteError
	}
	ui.Wrap(message).Color(ui.PageTheme().Danger)
}

func (a *App) collectionRunnerPresetRetry(labels i18n.Runner, message string) {
	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Wrap(message).Grow(1).MinWidth(0).Color(ui.PageTheme().Danger)
		if ui.Button(labels.RetryPresets).Outline().Clicked() {
			ui.After(a.loadCollectionRunnerPresets)
		}
	})
}

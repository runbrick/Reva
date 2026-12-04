package gui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/mcp"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/workspace"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type gitOpKind string

const (
	gitOpStatus  gitOpKind = "status"
	gitOpInit    gitOpKind = "init"
	gitOpClone   gitOpKind = "clone"
	gitOpCommit  gitOpKind = "commit"
	gitOpPush    gitOpKind = "push"
	gitOpPull    gitOpKind = "pull"
	gitOpResolve gitOpKind = "resolve"
	gitOpAbort   gitOpKind = "abort"
)

type gitJob struct {
	kind      gitOpKind
	dir       string
	name      string
	remoteURL string
	branch    string
	message   string
	file      string
	strategy  string
	creds     workspace.GitCredentials
	registry  *workspace.Registry
}

type gitJobResult struct {
	kind      gitOpKind
	status    workspace.GitStatus
	conflicts []string
	message   string
	clonedWS  *workspace.Workspace
}

type workspaceState struct {
	loaded     bool
	dir        string
	activeDir  string
	reg        *workspace.Registry
	workspaces []workspace.Workspace
	activeID   string

	// New local workspace form
	newName string
	newPath string

	// Git form fields
	gitRemote   string
	gitBranch   string
	gitAuthType workspace.AuthType
	gitUser     string
	gitSecret   string
	gitSSHKey   string
	commitMsg   string

	status    workspace.GitStatus
	conflicts []string
	lastMsg   string
	lastErr   string

	job    *gitJob
	effect *ui.EffectState[gitJobResult, *gitJob]
}

var workspaceAuthTypes = []workspace.AuthType{
	workspace.AuthNone,
	workspace.AuthHTTPS,
	workspace.AuthPAT,
	workspace.AuthSSH,
}

// InitWorkspaceDir configures the workspace registry base directory and the
// active workspace directory chosen at desktop startup.
func (a *App) InitWorkspaceDir(baseDir, activeDir string) {
	st := &a.workspace
	st.dir = baseDir
	st.activeDir = activeDir
	a.settings.dir = activeDir
	a.settings.dirError = nil
	if reg, err := workspace.OpenRegistry(baseDir); err == nil {
		st.loaded = true
		st.reg = reg
		st.workspaces = reg.List()
		st.activeID = reg.Active().ID
		if p := reg.Active().Path; p != "" {
			st.activeDir = p
			a.settings.dir = p
		}
	}
}

// activeWorkspaceDir returns the data directory for the active workspace without
// creating directories on disk.
func (a *App) activeWorkspaceDir() string {
	if a.workspace.reg != nil {
		if p := a.workspace.reg.Active().Path; p != "" {
			return p
		}
	}
	return a.workspace.activeDir
}

func (a *App) ensureWorkspaceLoaded() {
	st := &a.workspace
	if st.loaded {
		return
	}
	st.loaded = true
	if st.gitAuthType == "" {
		st.gitAuthType = workspace.AuthNone
	}
	dir := st.dir
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return
		}
	}
	st.dir = dir
	reg, err := workspace.OpenRegistry(dir)
	if err != nil {
		return
	}
	st.reg = reg
	st.workspaces = reg.List()
	st.activeID = reg.Active().ID
	if p := reg.Active().Path; p != "" {
		st.activeDir = p
	}
}

func (a *App) declareWorkspace(c ui.C) {
	st := &a.workspace
	if st.job == nil {
		return
	}
	if st.effect == nil {
		st.effect = ui.NewEffectKeyed(runGitJob)
	}
	ui.Effect(c.Key("workspace-git"), st.effect, st.job)
	res, err, ok := st.effect.Take()
	if !ok {
		return
	}
	st.job = nil
	if err != nil {
		if errors.Is(err, workspace.ErrMergeConflict) {
			st.conflicts = res.conflicts
			st.status = res.status
			st.lastErr = err.Error()
		} else {
			st.lastErr = err.Error()
		}
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		return
	}
	st.lastErr = ""
	st.status = res.status
	st.conflicts = res.status.Conflicted
	if res.message != "" {
		st.lastMsg = res.message
		a.Toast(a.S.Workspace.GitSection, res.message, ui.ToastSuccess)
	}
	if res.clonedWS != nil && st.reg != nil {
		st.workspaces = st.reg.List()
		a.switchToWorkspace(res.clonedWS.ID)
	}
}

func runGitJob(ctx context.Context, job *gitJob) (gitJobResult, error) {
	switch job.kind {
	case gitOpStatus:
		st, err := workspace.GitStatusInfo(ctx, job.dir)
		return gitJobResult{kind: job.kind, status: st}, err
	case gitOpInit:
		if err := workspace.GitInit(ctx, job.dir); err != nil {
			return gitJobResult{kind: job.kind}, err
		}
		st, err := workspace.GitStatusInfo(ctx, job.dir)
		return gitJobResult{kind: job.kind, status: st, message: "git init ok"}, err
	case gitOpClone:
		id := storage.NewID()
		dest := job.dir
		if dest == "" && job.registry != nil {
			dest = filepath.Join(job.registry.BaseDir(), "workspaces", id)
		}
		if err := workspace.GitClone(ctx, job.remoteURL, dest, job.branch, job.creds); err != nil {
			return gitJobResult{kind: job.kind}, err
		}
		var ws workspace.Workspace
		if job.registry != nil {
			name := strings.TrimSpace(job.name)
			if name == "" {
				name = filepath.Base(strings.TrimSuffix(job.remoteURL, ".git"))
			}
			var err error
			ws, err = job.registry.RegisterGit(workspace.Workspace{
				ID:         id,
				Name:       name,
				Path:       dest,
				RemoteURL:  job.remoteURL,
				Branch:     job.branch,
				AuthType:   job.creds.AuthType,
				Username:   job.creds.Username,
				SSHKeyPath: job.creds.SSHKeyPath,
			})
			if err != nil {
				return gitJobResult{kind: job.kind}, err
			}
		}
		st, _ := workspace.GitStatusInfo(ctx, dest)
		return gitJobResult{kind: job.kind, status: st, clonedWS: &ws, message: "cloned"}, nil
	case gitOpCommit:
		hash, err := workspace.GitCommit(ctx, job.dir, job.message, "", "")
		if err != nil {
			return gitJobResult{kind: job.kind}, err
		}
		st, _ := workspace.GitStatusInfo(ctx, job.dir)
		return gitJobResult{kind: job.kind, status: st, message: "commit " + hash}, nil
	case gitOpPush:
		if err := workspace.GitPush(ctx, job.dir, "origin", job.branch, job.creds); err != nil {
			return gitJobResult{kind: job.kind}, err
		}
		st, _ := workspace.GitStatusInfo(ctx, job.dir)
		return gitJobResult{kind: job.kind, status: st, message: "push ok"}, nil
	case gitOpPull:
		pullRes, err := workspace.GitPull(ctx, job.dir, "origin", job.branch, job.creds)
		st, _ := workspace.GitStatusInfo(ctx, job.dir)
		if err != nil {
			return gitJobResult{kind: job.kind, status: st, conflicts: pullRes.Conflicts}, err
		}
		return gitJobResult{kind: job.kind, status: st, message: "pull ok"}, nil
	case gitOpResolve:
		if err := workspace.GitResolveConflict(ctx, job.dir, job.file, job.strategy); err != nil {
			return gitJobResult{kind: job.kind}, err
		}
		st, _ := workspace.GitStatusInfo(ctx, job.dir)
		return gitJobResult{kind: job.kind, status: st, message: "resolved " + job.file}, nil
	case gitOpAbort:
		if err := workspace.GitAbortMerge(ctx, job.dir); err != nil {
			return gitJobResult{kind: job.kind}, err
		}
		st, _ := workspace.GitStatusInfo(ctx, job.dir)
		return gitJobResult{kind: job.kind, status: st, message: "merge aborted"}, nil
	default:
		return gitJobResult{}, nil
	}
}

func (a *App) switchToWorkspace(id string) {
	st := &a.workspace
	if st.reg == nil {
		return
	}
	ws, err := st.reg.Switch(id)
	if err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		return
	}
	a.applyActiveWorkspace(ws)
	a.Toast(a.S.Workspace.SwitchedNotice, ws.Name, ui.ToastSuccess)
}

func (a *App) applyActiveWorkspace(ws workspace.Workspace) {
	st := &a.workspace
	st.activeID = ws.ID
	st.activeDir = ws.Path
	if st.reg != nil {
		st.workspaces = st.reg.List()
	}
	// Cancel active tab work and reset workspace-scoped UI caches cleanly.
	for _, t := range a.tabs {
		a.Cancel(t)
	}
	a.tabs = nil
	a.active = 0
	a.request = requestState{}
	a.response = responseState{}
	a.tabBarState = tabsState{}
	a.env = envState{}
	a.collections = collectionsState{}
	a.collectionWorkspace = collectionWorkspaceState{}
	a.history = historyState{}
	a.p1 = p1State{}
	if a.mockserver.mgr != nil {
		a.mockserver.mgr.StopAll()
	}
	a.mockserver = mockserverState{}
	a.functional = functionalState{}
	a.loadtest = loadtestState{}
	a.plugins = pluginsState{}
	a.settings.dir = ws.Path
	a.settings.dirError = nil
	a.settings.sync = syncState{}

	// Re-open disk store for the switched workspace so Collections/Environments/History reflect it.
	if disk, err := store.Open(ws.Path); err == nil {
		a.Svc.Collections = disk.Collections()
		a.Svc.Environments = disk.Environments()
		a.Svc.History = disk.History()
		a.Svc.Settings = disk.Settings()
		a.ApplySettings(disk.Settings().Get())
	}
	_ = a.InitializeCollectionWorkspace(a.S.Collections.WorkspaceDefaultName)
	a.NewTab()
	st.job = &gitJob{kind: gitOpStatus, dir: ws.Path}
}

func (a *App) workspacePage(c ui.C) {
	a.ensureWorkspaceLoaded()
	c = c.Key("workspace-page")
	st, theme, labels := &a.workspace, c.Theme(), a.S.Workspace
	activeWS := workspace.Workspace{Path: st.dir}
	if st.reg != nil {
		activeWS = st.reg.Active()
	}

	ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
		ui.Column(c).FillWidth().Pad(Space4).Gap(Space4).Children(func() {
			ui.Text(c, labels.Title).FontSize(theme.Metrics.FontSizeL).Bold()

			// Workspaces list + Create local workspace card
			studioCard(c, labels.NewLocal, icons.HardDrive, func() {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.End).Children(func() {
					labeledFieldGrow(c, labels.WorkspaceName, 1, func() {
						ui.TextField(c, &st.newName, labels.WorkspaceName, labels.WorkspaceName).FillWidth()
					})
					labeledFieldGrow(c, labels.CustomPath, 1, func() {
						ui.TextField(c, &st.newPath, labels.CustomPath, labels.CustomPath).FillWidth()
					})
					if ui.Button(c, labels.Create).Icon(icons.Plus).Clicked() {
						c.After(func() {
							if st.reg == nil {
								return
							}
							ws, err := st.reg.CreateLocal(st.newName, st.newPath)
							if err != nil {
								a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
								return
							}
							st.newName, st.newPath = "", ""
							st.workspaces = st.reg.List()
							a.switchToWorkspace(ws.ID)
						})
					}
				})
				ui.Divider(c)
				for i, ws := range st.workspaces {
					kc := c.KeyInt(i)
					isActive := ws.ID == st.activeID
					ui.Row(kc).FillWidth().Gap(Space2).PadY(Space1).Items(ui.Center).Children(func() {
						icon := icons.Folder
						if ws.Type == workspace.TypeGit {
							icon = icons.Globe
						}
						ui.Icon(kc, icon).Size(Space4, Space4).Color(theme.MutedForeground)
						ui.Column(kc).Grow(1).MinWidth(0).Children(func() {
							title := ws.Name
							if ws.Default {
								title += " (" + labels.DefaultBadge + ")"
							}
							ui.Text(kc, title).Bold().Ellipsis()
							ui.Text(kc, ws.Path).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
						})
						if isActive {
							ui.Text(kc, labels.Active).Color(theme.Primary).Bold()
						} else if ui.Button(kc, labels.Switch).Outline().Clicked() {
							id := ws.ID
							c.After(func() { a.switchToWorkspace(id) })
						}
						if !ws.Default {
							if ui.Button(kc, labels.Delete).Icon(icons.Trash2).Outline().Clicked() {
								id := ws.ID
								c.After(func() {
									if st.reg == nil {
										return
									}
									wasActive := id == st.activeID
									if err := st.reg.Delete(id, false); err != nil {
										a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
										return
									}
									st.workspaces = st.reg.List()
									active := st.reg.Active()
									st.activeID = active.ID
									if wasActive {
										a.applyActiveWorkspace(active)
									}
								})
							}
						}
					})
				}
			})

			// Native Git Collaboration Card
			busy := st.job != nil
			studioCard(c, labels.GitSection, icons.Globe, func() {
				// Clone / Init controls
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.End).Children(func() {
					labeledFieldGrow(c, labels.RemoteURL, 1, func() {
						ui.TextField(c, &st.gitRemote, labels.RemoteURL, "https://github.com/org/repo.git").FillWidth()
					})
					labeledFieldWidth(c, labels.Branch, Space6*5, func() {
						ui.TextField(c, &st.gitBranch, labels.Branch, "main").FillWidth()
					})
					if ui.Button(c, labels.GitClone).Icon(icons.Download).Disabled(busy).Clicked() {
						c.After(func() {
							st.job = &gitJob{
								kind:      gitOpClone,
								name:      st.newName,
								remoteURL: st.gitRemote,
								branch:    st.gitBranch,
								creds: workspace.GitCredentials{
									AuthType:   st.gitAuthType,
									Username:   st.gitUser,
									Password:   st.gitSecret,
									SSHKeyPath: st.gitSSHKey,
								},
								registry: st.reg,
							}
						})
					}
					if ui.Button(c, labels.GitInit).Icon(icons.Plus).Outline().Disabled(busy).Clicked() {
						dir := activeWS.Path
						c.After(func() {
							st.job = &gitJob{kind: gitOpInit, dir: dir}
						})
					}
				})

				// Credentials row
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.End).Children(func() {
					labeledFieldWidth(c, labels.AuthType, Space6*5, func() {
						ui.Select(c, &st.gitAuthType, workspaceAuthTypes, func(t workspace.AuthType) string { return string(t) }).
							Label(labels.AuthType).FillWidth()
					})
					if st.gitAuthType == workspace.AuthSSH {
						labeledFieldGrow(c, labels.SSHKeyPath, 1, func() {
							ui.TextField(c, &st.gitSSHKey, labels.SSHKeyPath, "~/.ssh/id_ed25519").FillWidth()
						})
					} else {
						labeledFieldWidth(c, labels.Username, Space6*7, func() {
							ui.TextField(c, &st.gitUser, labels.Username, labels.Username).FillWidth()
						})
						labeledFieldGrow(c, labels.PasswordOrPAT, 1, func() {
							ui.TextField(c, &st.gitSecret, labels.PasswordOrPAT, labels.PasswordOrPAT).Secure().FillWidth()
						})
					}
				})

				ui.Divider(c)

				// Status + Commit/Push/Pull toolbar
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.TextField(c, &st.commitMsg, labels.CommitMessage, labels.CommitMessage).Grow(1).MinWidth(0)
					if ui.Button(c, labels.GitRefresh).Icon(icons.RefreshCw).Outline().Disabled(busy).Clicked() {
						dir := activeWS.Path
						c.After(func() { st.job = &gitJob{kind: gitOpStatus, dir: dir} })
					}
					if ui.Button(c, labels.GitCommit).Icon(icons.Check).Disabled(busy).Clicked() {
						dir := activeWS.Path
						msg := st.commitMsg
						c.After(func() { st.job = &gitJob{kind: gitOpCommit, dir: dir, message: msg} })
					}
					if ui.Button(c, labels.GitPull).Icon(icons.Download).Outline().Disabled(busy).Clicked() {
						dir := activeWS.Path
						c.After(func() {
							st.job = &gitJob{
								kind: gitOpPull, dir: dir, branch: st.gitBranch,
								creds: workspace.GitCredentials{
									AuthType: st.gitAuthType, Username: st.gitUser, Password: st.gitSecret, SSHKeyPath: st.gitSSHKey,
								},
							}
						})
					}
					if ui.Button(c, labels.GitPush).Icon(icons.Upload).Outline().Disabled(busy).Clicked() {
						dir := activeWS.Path
						c.After(func() {
							st.job = &gitJob{
								kind: gitOpPush, dir: dir, branch: st.gitBranch,
								creds: workspace.GitCredentials{
									AuthType: st.gitAuthType, Username: st.gitUser, Password: st.gitSecret, SSHKeyPath: st.gitSSHKey,
								},
							}
						})
					}
				})

				// Status summary
				if !st.status.IsRepo {
					ui.Text(c, labels.GitNotRepo).Muted()
				} else if st.status.Clean {
					ui.Text(c, fmt.Sprintf("[%s] %s", st.status.Branch, labels.GitClean)).Color(theme.Success)
				} else {
					summary := fmt.Sprintf("[%s] M:%d A:%d D:%d ?:%d !:%d",
						st.status.Branch, len(st.status.Modified), len(st.status.Added),
						len(st.status.Deleted), len(st.status.Untracked), len(st.status.Conflicted))
					ui.Text(c, summary).Bold()
					if st.status.DiffSummary != "" {
						ui.Paragraph(c, st.status.DiffSummary, 6).Mono().FillWidth().Pad(Space2).
							FontSize(theme.Metrics.FontSizeS).Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
					}
				}

				if st.lastErr != "" {
					ui.Wrap(c, st.lastErr).FillWidth().Color(theme.Danger)
				}

				// Conflict detection & resolution UI
				if len(st.conflicts) > 0 {
					ui.Divider(c)
					ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Text(c, labels.ConflictsTitle).Bold().Color(theme.Danger).Grow(1)
						if ui.Button(c, labels.AbortMerge).Outline().Disabled(busy).Clicked() {
							dir := activeWS.Path
							c.After(func() { st.job = &gitJob{kind: gitOpAbort, dir: dir} })
						}
					})
					for i, file := range st.conflicts {
						kc := c.KeyInt(i)
						f := file
						ui.Row(kc).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
							ui.Text(kc, f).Mono().Grow(1).MinWidth(0).Ellipsis()
							if ui.Button(kc, labels.ResolveOurs).Outline().Disabled(busy).Clicked() {
								dir := activeWS.Path
								c.After(func() { st.job = &gitJob{kind: gitOpResolve, dir: dir, file: f, strategy: "ours"} })
							}
							if ui.Button(kc, labels.ResolveTheirs).Outline().Disabled(busy).Clicked() {
								dir := activeWS.Path
								c.After(func() { st.job = &gitJob{kind: gitOpResolve, dir: dir, file: f, strategy: "theirs"} })
							}
						})
					}
				}
			})

			// Also show MCP Quick-Copy Card here for convenience.
			a.mcpSettingsCard(c)
		})
	})
}

// mcpSettingsCard renders the MCP Server client configuration card (used in
// Settings -> Data and in the Workspace page).
func (a *App) mcpSettingsCard(c ui.C) {
	theme, labels := c.Theme(), a.S.MCP
	dir := a.activeWorkspaceDir()
	if dir == "" {
		dir = a.settings.dir
	}
	cfgJSON := mcp.ClientConfigJSON("reva-mcp", dir)
	studioCard(c, labels.Title, icons.SquareTerminal, func() {
		ui.Wrap(c, labels.Description).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
		ui.Text(c, labels.ToolsLabel).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
		ui.Paragraph(c, cfgJSON, 8).Mono().FillWidth().Pad(Space2).
			FontSize(theme.Metrics.FontSizeS).Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Text(c, labels.StdioHint).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).Ellipsis()
			if ui.Button(c, labels.CopyConfig).Icon(icons.Copy).Outline().Clicked() {
				snippet := cfgJSON
				c.After(func() {
					if err := app.SetClipboardText(snippet); err != nil {
						a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
						return
					}
					a.Toast(labels.Copied, labels.Title, ui.ToastSuccess)
				})
			}
		})
	})
}

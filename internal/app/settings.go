package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/luzov/kiichat/internal/api"
	"github.com/luzov/kiichat/internal/store"
)

// settingsBlock is a titled section separated from the next by a hairline.
func settingsBlock(title string, body func()) {
	ui.Column().Style(
		s.Gap(10),
		s.Padding(0, 0, 16, 0),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		body()
	})
}

func fieldRow(label string, input func()) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		input()
	})
}

// -------------------------------------------------------------- appearance

func (a *App) appearanceSettings() {
	settingsBlock("主题", func() {
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			for _, theme := range store.Themes {
				a.themeCard(theme)
			}
		})
		ui.Text("每套主题都有浅色与深色两种外观，选中的组合会记住。").Style(
			s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	settingsBlock("外观", func() {
		mode := func(label string, dark bool, icon *ui.SVG) {
			selected := func() bool {
				a.dark.Get()
				return a.dark.Peek() == dark
			}
			ui.Button("").Style(
				s.Height(30),
				s.Padding(0, 12),
				s.Gap(6),
				s.Radius(7),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Background(s.Palette.Background),
				s.FontSize(12),
				s.When(selected, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
			).Label(label).OnClick(func() {
				if a.dark.Peek() != dark {
					a.toggleTheme()
				}
			}).Children(func() {
				ui.Icon(icon).Style(s.Width(14), s.Height(14))
				ui.Text(label).Style(s.NoWrap(true))
			})
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			mode("浅色", false, iconSun)
			mode("深色", true, iconMoon)
		})
	})
}

func (a *App) themeCard(theme store.Theme) {
	spec := specFor(theme)
	selected := func() bool {
		a.themeName.Get()
		return a.themeName.Peek() == string(theme)
	}
	ui.Button("").Style(
		s.Width(150),
		s.Height(82),
		s.Padding(10),
		s.Gap(7),
		s.Direction(s.Vertical),
		s.Align(s.Start),
		s.Justify(s.Center),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		s.BorderWidth(2),
		s.BorderColor(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.When(selected, s.BorderColor(s.Palette.Accent)),
		s.When(func() bool { return !selected() }, s.BorderColor(s.Palette.Border)),
	).Label("主题：" + theme.Label()).OnClick(func() {
		a.setThemeName(theme)
	}).Children(func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(18), s.Height(18), s.Radius(5), s.Background(spec.light.bg), s.BorderWidth(1), s.BorderColor(spec.light.border))
			ui.Box().Style(s.Width(18), s.Height(18), s.Radius(5), s.Background(spec.dark.bg), s.BorderWidth(1), s.BorderColor(spec.dark.border))
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(999), s.Background(spec.light.accent))
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(999), s.Background(spec.dark.accent))
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(theme.Label()).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.Show(selected, func() {
				ui.Text("当前").Style(s.FontSize(10), s.TextColor(s.Palette.Accent))
			})
		})
	})
}

// ----------------------------------------------------------------- network

func (a *App) networkSettings() {
	option := func(label string, mode string, description string) {
		selected := func() bool {
			a.proxyMode.Get()
			return a.proxyMode.Peek() == mode
		}
		ui.Row().Style(
			s.Gap(10),
			s.Padding(10, 12),
			s.Radius(8),
			s.BorderWidth(1),
			s.BorderColor(s.Transparent),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.When(selected, s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
		).Label(label).OnClick(func() { a.setProxyMode(mode) }).Children(func() {
			ui.Box().Style(
				s.Width(14), s.Height(14), s.Radius(999),
				s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
				s.When(selected, s.BorderWidth(4), s.BorderColor(s.Palette.Accent)),
			)
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				ui.Text(label).Style(s.FontSize(13))
				ui.Text(description).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
	}
	settingsBlock("代理", func() {
		option("跟随系统", string(store.ProxySystem), "读取系统代理，以及 HTTP_PROXY / HTTPS_PROXY 环境变量")
		option("不使用代理", string(store.ProxyNone), "所有请求直接连接")
		option("自定义代理", string(store.ProxyCustom), "填一个地址，例如 http://127.0.0.1:7890")
		ui.Show(func() bool { return a.proxyMode.Get() == string(store.ProxyCustom) }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.proxyDraft).
					Placeholder("http://127.0.0.1:7890").
					Label("代理地址").
					Style(s.Grow(1), s.Height(32), s.Radius(8))
				ghostButton("应用", a.applyProxy)
			})
		})
	})
}

func (a *App) setProxyMode(mode string) {
	a.proxyMode.Set(mode)
	if mode == string(store.ProxyCustom) {
		return
	}
	a.st.Proxy = store.Proxy{Mode: store.ProxyMode(mode)}
	a.persist()
	a.c.Toast("网络设置已应用")
}

func (a *App) applyProxy() {
	raw := strings.TrimSpace(a.proxyDraft.Peek())
	if raw == "" {
		a.notice.Set("代理地址不能为空。")
		return
	}
	a.st.Proxy = store.Proxy{Mode: store.ProxyCustom, URL: raw}
	a.persist()
	a.notice.Set("")
	a.c.Toast("代理已应用")
}

// -------------------------------------------------------------------- chat

func (a *App) chatSettings() {
	settingsBlock("系统提示词", func() {
		ui.TextArea(a.systemDraft).
			Lines(3, 10).
			Placeholder("例如：你是一个简洁、准确的中文助手。").
			Label("系统提示词").
			Style(
				s.Width(s.Fill),
				s.MinHeight(96),
				s.MaxHeight(240),
				s.Padding(8, 10),
				s.Radius(8),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Background(s.Palette.Surface),
			)
		ui.Text("每次发送都会把它放在对话最前面；留空则不发送。只保存在本机。").Style(
			s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	settingsBlock("采样温度", func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.temperatureDraft).
				Placeholder("留空用接口默认值").
				Label("采样温度").
				Style(s.Width(200), s.Height(32), s.Radius(8))
			ui.Text("0–2。越低越稳定，越高越发散；Claude 接口会压到 1 以内。").Style(
				s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		})
	})
	ui.Watch(a.systemDraft.Get, func(value, _ string) {
		if a.paramsStatus.Peek() != "" {
			a.paramsStatus.Set("")
		}
	})
	ui.Watch(a.temperatureDraft.Get, func(value, _ string) {
		if a.paramsStatus.Peek() != "" {
			a.paramsStatus.Set("")
		}
	})
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.PrimaryButton("保存对话设置").Style(s.Height(32), s.Padding(0, 16), s.FontSize(12)).OnClick(a.saveChatParams)
		ui.Show(func() bool { return a.paramsStatus.Get() != "" }, func() {
			ui.Text(a.paramsStatus).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *App) saveChatParams() {
	rawTemperature := strings.TrimSpace(a.temperatureDraft.Peek())
	var temperature *float64
	if rawTemperature != "" {
		var value float64
		if _, err := fmt.Sscanf(rawTemperature, "%f", &value); err != nil || value < 0 || value > 2 {
			a.paramsStatus.Set("温度需为 0 到 2 之间的数字；留空表示使用接口默认值。")
			return
		}
		temperature = &value
	}
	a.st.SystemPrompt = strings.TrimSpace(a.systemDraft.Peek())
	a.st.Temperature = temperature
	a.persist()
	a.paramsStatus.Set("已保存，下次发送即生效。")
}

// ------------------------------------------------------------------ models

func (a *App) modelSettings() {
	settingsBlock("接口", func() {
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			ui.For(a.providers, func(provider *store.Provider) string {
				return fmt.Sprintf("%s\x00%s\x00%d", provider.ID, provider.Name, len(provider.Models))
			}, func(provider *store.Provider) {
				active := func() bool { return a.epSelected.Get() == provider.ID }
				current := func() bool { return a.selectedProvider.Get() == provider.ID }
				ui.Button("").Style(
					s.Height(30),
					s.Padding(0, 11),
					s.Gap(6),
					s.Radius(999),
					s.FontSize(12),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Background(s.Palette.Background),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.When(active, s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong), s.TextColor(s.Palette.Text)),
				).Label("供应商：" + provider.Name).OnClick(func() { a.loadProvider(provider) }).Children(func() {
					ui.Text(provider.Name).Style(s.NoWrap(true))
					if len(provider.Models) == 0 {
						ui.Text("无模型").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					}
					ui.Show(current, func() {
						ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(s.Palette.Accent))
					})
				})
			})
			ui.Button("").Style(
				s.Height(30),
				s.Padding(0, 11),
				s.Gap(5),
				s.Radius(999),
				s.FontSize(12),
				s.BorderWidth(1),
				s.BorderStyle(s.Dashed),
				s.BorderColor(s.Palette.BorderStrong),
				s.Background(s.Transparent),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			).Label("添加供应商").OnClick(func() { a.loadProvider(nil) }).Children(func() {
				ui.Icon(iconPlus).Style(s.Width(12), s.Height(12))
				ui.Text("添加供应商")
			})
		})
	})
	a.providerEditor()
	a.catalogDialog()
}

func (a *App) providerEditor() {
	ui.Column().Style(
		s.Gap(14),
		s.Padding(16),
		s.Radius(10),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(func() string {
				if a.epSelected.Get() != "" {
					return "编辑接口"
				}
				return "新增接口"
			}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1))
			ui.Show(func() bool { return a.epSelected.Get() != "" && a.selectedProvider.Get() != a.epSelected.Get() }, func() {
				ghostButton("设为当前", func() { a.selectProvider(a.epID) })
			})
		})

		fieldRow("接口格式", func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, format := range store.APIFormats {
						format := format
						selected := func() bool {
							a.epAPI.Get()
							return a.epAPI.Peek() == string(format)
						}
						ui.Button("").Style(
							s.Height(28),
							s.Padding(0, 10),
							s.Radius(7),
							s.FontSize(11),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
							s.Background(s.Palette.Background),
							s.When(selected, s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent)),
						).Label(format.Label()).Tooltip(format.Description()).OnClick(func() {
							a.epAPI.Set(string(format))
						}).Children(func() {
							ui.Text(format.Label()).Style(s.NoWrap(true))
						})
					}
				})
				ui.Text(func() string {
					return store.ApiFormat(a.epAPI.Get()).Description()
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})

		fieldRow("名称", func() {
			ui.TextInput(a.epName).Placeholder("名称，例如 OpenAI").Label("名称").Style(s.Height(32), s.Radius(8))
		})
		fieldRow("Base URL", func() {
			ui.TextInput(a.epBase).Placeholder("https://api.openai.com/v1").Label("Base URL").Style(s.Height(32), s.Radius(8))
		})
		ui.Text(func() string {
			base := strings.TrimSpace(a.epBase.Get())
			if base == "" {
				return "填写 Base URL 后显示实际请求地址。"
			}
			normalized := api.NormalizeBase(base)
			format := store.ApiFormat(a.epAPI.Get())
			return "对话：" + normalized + "/" + format.CompletionEndpoint() + "　模型列表：" + normalized + "/models"
		}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

		fieldRow("API Key", func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.epKey).
					Placeholder("只在请求该接口时发送").
					Password(func() bool { return !a.showKey.Get() }).
					Label("API Key").
					Style(s.Grow(1), s.Height(32), s.Radius(8))
				ui.Show(a.showKey, func() {
					a.iconButton("隐藏 API Key", iconEyeOff, func() { a.showKey.Set(false) })
				}, func() {
					a.iconButton("显示 API Key", iconEye, func() { a.showKey.Set(true) })
				})
			})
		})
		fieldRow("默认输出上限", func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.epMax).Placeholder("8192").Label("默认输出上限").Style(s.Width(160), s.Height(32), s.Radius(8))
				ui.Text("模型未单独设置时使用。各模型的独立上限在获取结果里显示。").Style(
					s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			})
		})

		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Button("").Style(
				s.Height(30), s.Padding(0, 12), s.Gap(5), s.Radius(7), s.FontSize(12),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
			).Label("获取模型").Disabled(func() bool { return a.epFetching.Get() }).OnClick(a.fetchModels).Children(func() {
				ui.Icon(iconRetry).Style(s.Width(13), s.Height(13))
				ui.Text(func() string {
					if a.epFetching.Get() {
						return "获取中…"
					}
					return "获取模型"
				}).Style(s.FontSize(12))
			})
			ui.PrimaryButton("保存").Style(s.Height(30), s.Padding(0, 16), s.FontSize(12)).OnClick(func() { a.saveProvider() })
			ui.Show(func() bool { return a.epSelected.Get() != "" }, func() {
				ui.Button("").Style(
					s.Height(30), s.Padding(0, 10), s.Radius(7), s.FontSize(12),
					s.TextColor(s.Palette.Danger), s.Background(s.Transparent), s.BorderWidth(0),
					s.Hover(s.Background(s.Palette.SurfacePressed)),
				).Label("删除").OnClick(func() {
					a.pendingProvider = a.epID
					a.confirmProvider.Set(true)
				}).Children(func() {
					ui.Text("删除").Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
				})
			})
		})
		ui.Show(func() bool { return a.epStatus.Get() != "" }, func() {
			ui.Text(a.epStatus).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool { return len(a.epModels.Get()) > 0 }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("已保留 %d 个模型", len(a.epModels.Get()))
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ghostButton("管理", func() {
					a.catPicked.Set(pickedIDs(a.epModels.Peek()))
					a.catModels.Set(append([]store.ModelInfo(nil), a.epModels.Peek()...))
					a.catQuery.Set("")
					a.catOpen.Set(true)
				})
			})
		})
	})
}

// loadProvider fills the editor from a provider, or clears it for a new one.
func (a *App) loadProvider(provider *store.Provider) {
	if provider == nil {
		a.epID = ""
		a.epName.Set("")
		a.epBase.Set("")
		a.epKey.Set("")
		a.epMax.Set("8192")
		a.epAPI.Set(string(store.APIOpenAIChat))
		a.epStatus.Set("")
		a.epModels.Set([]store.ModelInfo{})
	} else {
		a.epID = provider.ID
		a.epName.Set(provider.Name)
		a.epBase.Set(provider.BaseURL)
		a.epKey.Set(provider.APIKeyPlain())
		max := provider.MaxTokens
		if max == 0 {
			max = store.DefaultMaxTokens
		}
		a.epMax.Set(fmt.Sprintf("%d", max))
		a.epAPI.Set(string(provider.API))
		a.epStatus.Set("")
		a.epModels.Set(append([]store.ModelInfo(nil), provider.Models...))
	}
	a.epSelected.Set(a.epID)
	a.showKey.Set(false)
	a.epFetching.Set(false)
}

func (a *App) selectProvider(id string) {
	if id == "" {
		return
	}
	a.st.SelectedProvider = id
	a.selectedProvider.Set(id)
	a.refreshSessions()
	a.persist()
	a.c.Toast("已设为当前供应商")
}

func (a *App) saveProvider() bool {
	base := strings.TrimSpace(a.epBase.Peek())
	if base == "" {
		a.epStatus.Set("Base URL 不能为空。")
		return false
	}
	name := strings.TrimSpace(a.epName.Peek())
	if name == "" {
		name = hostOf(base)
	}
	maxTokens := uint32(store.DefaultMaxTokens)
	if raw := strings.TrimSpace(a.epMax.Peek()); raw != "" {
		var parsed uint32
		if _, err := fmt.Sscanf(raw, "%d", &parsed); err == nil && parsed > 0 {
			if parsed > 2_000_000 {
				parsed = 2_000_000
			}
			maxTokens = parsed
		}
	}
	apiFormat := store.ApiFormat(a.epAPI.Peek())
	if !apiFormat.Valid() {
		apiFormat = store.APIOpenAIChat
	}
	key := strings.TrimSpace(a.epKey.Peek())
	models := append([]store.ModelInfo(nil), a.epModels.Peek()...)
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })

	if a.epID == "" {
		provider := store.NewProvider(name, base)
		provider.SetAPIKey(key)
		provider.API = apiFormat
		provider.MaxTokens = maxTokens
		provider.Models = models
		a.st.Providers = append(a.st.Providers, provider)
		a.epID = provider.ID
		if a.st.SelectedProvider == "" {
			a.st.SelectedProvider = provider.ID
			a.selectedProvider.Set(provider.ID)
		}
	} else if provider := a.st.ProviderByID(a.epID); provider != nil {
		provider.Name = name
		provider.BaseURL = base
		provider.SetAPIKey(key)
		provider.API = apiFormat
		provider.MaxTokens = maxTokens
		provider.Models = models
	}
	a.epSelected.Set(a.epID)
	a.epStatus.Set("已保存。")
	a.notice.Set("")
	a.refreshProviders()
	a.refreshSessions()
	a.persist()
	return true
}

func (a *App) deleteProvider(id string) {
	if id == "" {
		return
	}
	remaining := make([]*store.Provider, 0, len(a.st.Providers))
	for _, provider := range a.st.Providers {
		if provider.ID != id {
			remaining = append(remaining, provider)
		}
	}
	a.st.Providers = remaining
	if a.st.SelectedProvider == id {
		a.st.SelectedProvider = ""
		if len(a.st.Providers) > 0 {
			a.st.SelectedProvider = a.st.Providers[0].ID
		}
		a.selectedProvider.Set(a.st.SelectedProvider)
	}
	for _, session := range a.st.Sessions {
		if session.ProviderID == id {
			session.ProviderID = ""
			session.Model = ""
		}
	}
	if a.epID == id {
		a.loadProvider(nil)
	}
	a.refreshProviders()
	a.refreshSessions()
	a.persist()
}

func hostOf(base string) string {
	rest := base
	if _, after, ok := strings.Cut(base, "://"); ok {
		rest = after
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

// --------------------------------------------------------- model catalog

func (a *App) fetchModels() {
	if a.epFetching.Peek() {
		return
	}
	base := strings.TrimSpace(a.epBase.Peek())
	if base == "" {
		a.epStatus.Set("先填写 Base URL。")
		return
	}
	format := store.ApiFormat(a.epAPI.Peek())
	if !format.Valid() {
		format = store.APIOpenAIChat
	}
	key := strings.TrimSpace(a.epKey.Peek())
	a.epFetching.Set(true)
	a.epStatus.Set("正在获取模型列表…")
	go func() {
		models, err := api.FetchModels(context.Background(), base, key, format, a.st.Proxy)
		a.c.Post(func() { a.applyFetched(models, err) })
	}()
}

func (a *App) applyFetched(models []store.ModelInfo, err error) {
	a.epFetching.Set(false)
	if err != nil {
		a.epStatus.Set("获取失败：" + err.Error())
		return
	}
	saved := a.epModels.Peek()
	savedByID := map[string]store.ModelInfo{}
	for _, model := range saved {
		savedByID[model.ID] = model
	}
	merged := make([]store.ModelInfo, 0, len(models)+len(saved))
	seen := map[string]bool{}
	for _, model := range models {
		if old, ok := savedByID[model.ID]; ok {
			if model.MaxTokens == 0 {
				model.MaxTokens = old.MaxTokens
			}
			if model.ContextWindow == 0 {
				model.ContextWindow = old.ContextWindow
			}
		}
		merged = append(merged, model)
		seen[model.ID] = true
	}
	for _, model := range saved {
		if !seen[model.ID] {
			merged = append(merged, model)
		}
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].ID < merged[j].ID })
	picked := pickedIDs(saved)
	if len(picked) == 0 {
		for _, model := range models {
			picked = append(picked, model.ID)
		}
	}
	a.catModels.Set(merged)
	a.catPicked.Set(picked)
	a.catQuery.Set("")
	a.catOpen.Set(true)
	a.epStatus.Set(fmt.Sprintf("获取到 %d 个模型，已保留 %d 个。", len(merged), len(picked)))
}

func pickedIDs(models []store.ModelInfo) []string {
	out := make([]string, 0, len(models))
	for _, model := range models {
		out = append(out, model.ID)
	}
	return out
}

func (a *App) isPicked(id string) bool {
	for _, picked := range a.catPicked.Get() {
		if picked == id {
			return true
		}
	}
	return false
}

func (a *App) togglePicked(id string) {
	current := a.catPicked.Peek()
	out := make([]string, 0, len(current)+1)
	found := false
	for _, picked := range current {
		if picked == id {
			found = true
			continue
		}
		out = append(out, picked)
	}
	if !found {
		out = append(out, id)
	}
	a.catPicked.Set(out)
	a.epStatus.Set(fmt.Sprintf("已保留 %d / %d 个模型，关闭面板自动保存。", len(out), len(a.catModels.Peek())))
}

func (a *App) catalogRows() []store.ModelInfo {
	query := strings.ToLower(strings.TrimSpace(a.catQuery.Get()))
	out := []store.ModelInfo{}
	for _, model := range a.catModels.Get() {
		if query == "" || strings.Contains(strings.ToLower(model.ID), query) {
			out = append(out, model)
		}
	}
	return out
}

func (a *App) catalogDialog() {
	ui.Dialog(a.catOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(600),
			s.MaxWidth(s.Percent(92)),
			s.MaxHeight(s.Percent(86)),
			s.Padding(18),
			s.Gap(10),
			s.Radius(12),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.BorderStrong),
		)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text("选择模型").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.Grow(1))
			a.iconButton("关闭", iconX, func() { a.catOpen.Set(false) })
		})
		ui.Text("用 + / − 加入或移除，完成后写入供应商。").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.TextInput(a.catQuery).Placeholder("搜索模型，例如 deepseek").Label("搜索模型").Style(s.Height(32), s.Radius(8))
		ui.ScrollView().Style(s.MaxHeight(380), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.For(a.catalogRows, func(model store.ModelInfo) string { return model.ID }, func(model store.ModelInfo) {
					kept := func() bool { return a.isPicked(model.ID) }
					meta := "—"
					parts := []string{}
					if model.ContextWindow > 0 {
						parts = append(parts, fmt.Sprintf("上下文 %d", model.ContextWindow))
					}
					if model.MaxTokens > 0 {
						parts = append(parts, fmt.Sprintf("输出 %d", model.MaxTokens))
					}
					if len(parts) > 0 {
						meta = strings.Join(parts, " · ")
					}
					ui.Row().Style(
						s.Gap(8), s.Padding(7, 8), s.Radius(7),
						s.When(kept, s.Background(s.Palette.SurfaceHover)),
					).Children(func() {
						ui.Text(model.ID).Style(s.FontSize(13), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						ui.Text(meta).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(220))
						ui.Show(kept, func() {
							a.iconButton("移除模型 "+model.ID, iconMinus, func() { a.togglePicked(model.ID) })
						}, func() {
							a.iconButton("添加模型 "+model.ID, iconPlus, func() { a.togglePicked(model.ID) })
						})
					})
				})
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("已保留 %d / %d 个", len(a.catPicked.Get()), len(a.catModels.Get()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ghostButton("取消", func() { a.catOpen.Set(false) })
			ui.PrimaryButton("完成并保存").Style(s.Height(30), s.Padding(0, 14), s.FontSize(12)).OnClick(a.finishCatalog)
		})
	})
}

func (a *App) finishCatalog() {
	picked := map[string]bool{}
	for _, id := range a.catPicked.Peek() {
		picked[id] = true
	}
	models := make([]store.ModelInfo, 0, len(picked))
	for _, model := range a.catModels.Peek() {
		if picked[model.ID] {
			models = append(models, model)
		}
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	a.epModels.Set(models)
	a.catOpen.Set(false)
	if a.saveProvider() {
		a.epStatus.Set(fmt.Sprintf("已保存 %d 个模型。", len(models)))
	}
}

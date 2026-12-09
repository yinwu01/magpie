# magpie 补丁清单（yinwu01，2026-12-09 这一轮）

每行一个提交，一个提交只修一个 issue，都直接基于当时的 `origin/main`，互不依赖。作者 yinwu01，提交里没有别的署名行。
每个提交的正文写了原因、改法、跑了什么（旧代码上红、改后通过、手工把修复撤掉再红一次）和没试什么。全部只在 Linux x86_64 上跑过，macOS 和 Windows 没跑，整套测试没跑。

## 这一轮的新提交（4 个）

| Issue | 改了什么 | 提交 | 类型 |
| --- | --- | --- | --- |
| [#9605](https://github.com/yetone/magpie/issues/9605) | TUI 的钱包窗口（只有余额、没有占比）显示余额文字，不再画成 0% 进度条。 | [`cd84742c`](https://github.com/yinwu01/magpie/commit/cd84742cf78e0ced2f153a207862f86bbdc93e3d) tui: a wallet window says its balance, not a 0% meter (#9605) | 代码 |
| [#9390](https://github.com/yetone/magpie/issues/9390) | WorkBuddy 账号切换在任何 umask 下都保留应用文件原有的权限（umask 077 下仍为 0644）。 | [`b427a458`](https://github.com/yinwu01/magpie/commit/b427a458e9166aae9a73e247adf8a9552efe541c) provider: a WorkBuddy switch keeps the app's file mode under any umask (#9390) | 代码 |
| [#8141](https://github.com/yetone/magpie/issues/8141) | 已用尽档里，未到 100% 的账号排在 100% 且花赠额（credits）的账号之前，后者仍排在 100% 且无 credits 的账号之前。 | [`6db7d548`](https://github.com/yinwu01/magpie/commit/6db7d548efcc126f00486834d82bb00367416b5f) routing: an account at 98-99% goes before one spending credits (#8141) | 代码 |
| [#9600](https://github.com/yetone/magpie/issues/9600) | agyUsage 用 atomic 计数读取次数，TestAgyLoopSwitchesOnAcpQuotaRefusal 在 -race 下不再报数据竞争。 | [`c8dcb09d`](https://github.com/yinwu01/magpie/commit/c8dcb09dd9c38d768e31e2937f9b21c429959f03) provider tests: agyUsage counts its reads atomically (#9600) | 测试 |

## 之前贴在 issue 里、还没合的提交（5 个）

这些 issue 都还开着。提交没有改动过，今天在 `origin/main` 上重新套用并重跑了各自的测试，都通过。

| Issue | 改了什么 | 提交 | 提交日期 |
| --- | --- | --- | --- |
| [#9375](https://github.com/yetone/magpie/issues/9375) | TestCombinedOutputOwnRuns 在临时目录经过符号链接或路径含空格时仍然通过（今天的 main 上同样条件下会失败）。 | [`f6125f86`](https://github.com/yinwu01/magpie/commit/f6125f8683ca2a416baf4584575e33c61f521742) proc tests: TestCombinedOutputOwnRuns reads pwd whole, links followed (#9375) | 2026-12-07 |
| [#9346](https://github.com/yetone/magpie/issues/9346) | Claude 工作目录相关测试按行读取 pwd 写出的目录，临时目录路径含空格时不再被拆成多个词而失败。 | [`8eb7a6d0`](https://github.com/yinwu01/magpie/commit/8eb7a6d04096abdc67f97e86bf2d7e75cb1a3201) gateway tests: a Claude work folder path with spaces is read whole (#9346) | 2026-12-07 |
| [#9201](https://github.com/yetone/magpie/issues/9201) | 在今天的 main 上，routing.css 里四处固定字重改为跟随所选字体的 calc 写法后，font-weight-follows 两个引擎都通过。 | [`8ca1a12b`](https://github.com/yinwu01/magpie/commit/8ca1a12b638bdd0b0d13db905df617603a440882) routing: the coin's sign and a group's history take the chosen font's weight (#9201) | 2026-12-07 |
| [#8245](https://github.com/yetone/magpie/issues/8245) | Agent 检测的文件系统调用最多等 3 秒，超时按"未知"处理并沿用上次结果，Library、备份、同步和保存配置不再被一个不返回的 open 卡死。 | [`abd7333e`](https://github.com/yinwu01/magpie/commit/abd7333e4fd291753e6a4a9fc2cb22c60153fc5d) agent: a detection whose open never returns answers in a few seconds (#8245) | 2026-12-02 |
| [#8245](https://github.com/yetone/magpie/issues/8245) | 应用此提交后，JetBrains Copilot 检测在 Google 目录下只打开 AndroidStudio* 目录，不再打开 Google/Chrome，Library 页不再因该目录的 open 卡住。 | [`a9c7e136`](https://github.com/yinwu01/magpie/commit/a9c7e136e1fd3511da1ea120be3104f9ed709b1c) agent: the JetBrains Copilot detection opens no other app's folder (#8245) | 2026-11-30 |

## 怎么取

单个提交：每个提交在自己的分支上（表里的链接页面顶部有分支名），例如

```
git fetch https://github.com/yinwu01/magpie fix/9605-tui-wallet-cell && git cherry-pick FETCH_HEAD
```

生成时 `origin/main` 在 `78138bad02`，表里每个提交都核对过确实在 fork 的对应分支顶端。

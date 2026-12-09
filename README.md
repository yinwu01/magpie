# magpie 补丁清单（yinwu01，2026-12-09 这一轮）

每行一个提交，一个提交只修一个 issue，都直接基于当时的 `origin/main`，互不依赖。作者 yinwu01，提交里没有别的署名行。
每个提交的正文写了原因、改法、跑了什么（旧代码上红、改后通过、手工把修复撤掉再红一次）和没试什么。全部只在 Linux x86_64 上跑过，macOS 和 Windows 没跑，整套测试没跑。

## 这一轮的新提交（20 个）

| Issue | 改了什么 | 提交 | 类型 |
| --- | --- | --- | --- |
| [#9606](https://github.com/yetone/magpie/issues/9606) | 只有钱包窗口的卡片在菜单栏显示余额，不再显示“0% used”；套餐卡旁的钱包也不再多出一个 0%；卡片自身余额下保留钱包行。 | [`6b954c80`](https://github.com/yinwu01/magpie/commit/6b954c80b3ffbf8d8cd0725ce933e54061cd9166) tray: a wallet-only card says its balance, not 0% used (#9606) | 代码 |
| [#9605](https://github.com/yetone/magpie/issues/9605) | TUI 的钱包窗口（只有余额、没有占比）显示余额文字，不再画成 0% 进度条。 | [`cd84742c`](https://github.com/yinwu01/magpie/commit/cd84742cf78e0ced2f153a207862f86bbdc93e3d) tui: a wallet window says its balance, not a 0% meter (#9605) | 代码 |
| [#9390](https://github.com/yetone/magpie/issues/9390) | WorkBuddy 账号切换在任何 umask 下都保留应用文件原有的权限（umask 077 下仍为 0644）。 | [`b427a458`](https://github.com/yinwu01/magpie/commit/b427a458e9166aae9a73e247adf8a9552efe541c) provider: a WorkBuddy switch keeps the app's file mode under any umask (#9390) | 代码 |
| [#9325](https://github.com/yetone/magpie/issues/9325) | Codex 登录工作区的 x-openai-account-routing-override 不再随请求发给号池账号；以其他账号签名转发的 compaction 也不再带 luna-reserve、turn-state 和这个头，Codex 自己的登录仍带上它们。 | [`cac17eb0`](https://github.com/yinwu01/magpie/commit/cac17eb0f496a14d7b56ed8c7d41a78b67286893) gateway: x-openai-account-routing-override stays off pool accounts (#9325) | 代码 |
| [#8141](https://github.com/yetone/magpie/issues/8141) | 已用尽档里，未到 100% 的账号排在 100% 且花赠额（credits）的账号之前，后者仍排在 100% 且无 credits 的账号之前。 | [`6db7d548`](https://github.com/yinwu01/magpie/commit/6db7d548efcc126f00486834d82bb00367416b5f) routing: an account at 98-99% goes before one spending credits (#8141) | 代码 |
| [#9623](https://github.com/yetone/magpie/issues/9623) | twoAccountPlugin 先在测试 HOME 写入空 catalog，它启动的插件 host 不再后台同步 models.dev，probeRows 改 http.DefaultClient.Transport 时不再有数据竞争。 | [`64f34858`](https://github.com/yinwu01/magpie/commit/64f34858afa4e1ced7ef4277cafb358c64b0fd98) provider tests: twoAccountPlugin's hosts sync no catalog under probeRows (#9623) | 测试 |
| [#9600](https://github.com/yetone/magpie/issues/9600) | agyUsage 用 atomic 计数读取次数，TestAgyLoopSwitchesOnAcpQuotaRefusal 在 -race 下不再报数据竞争。 | [`c8dcb09d`](https://github.com/yinwu01/magpie/commit/c8dcb09dd9c38d768e31e2937f9b21c429959f03) provider tests: agyUsage counts its reads atomically (#9600) | 测试 |
| [#9578](https://github.com/yetone/magpie/issues/9578) | plugin-key-hint 比对插件图标解析后的地址，src 为相对路径（#8015）时在两个引擎里通过。 | [`5308a7d9`](https://github.com/yinwu01/magpie/commit/5308a7d9121d521f7e2ec7835f95c6b67b68a13b) gui tests: plugin-key-hint reads the picture's resolved address (#9578) | 测试 |
| [#9511](https://github.com/yetone/magpie/issues/9511) | plugin-registry-icon 测试改用 reader.cjs 的 recordNavigationErrors，WebKit 在第二次 goto 时被截断的 translate 读取不再算页面错误。 | [`bf5125b0`](https://github.com/yinwu01/magpie/commit/bf5125b0146439bc9588c075217fc4409ae126da) gui tests: plugin-registry-icon lets off WebKit's cut-off reads (#9511) | 测试 |
| [#9493](https://github.com/yetone/magpie/issues/9493) | form-align 的页面和 Connect 页都改用 recordNavigationErrors，WebKit 下导航截断的 /api 读取不再记为页面错误。 | [`511978fb`](https://github.com/yinwu01/magpie/commit/511978fb50f1822107eac926a56bb4c019210f2b) gui tests: form-align lets WebKit cut off reads on navigation (#9493) | 测试 |
| [#9491](https://github.com/yetone/magpie/issues/9491) | phone-web 的手机标签检查现在读页面标签 #nav > button[data-view]，不再读到分组标题的折叠按钮。 | [`3b59050f`](https://github.com/yinwu01/magpie/commit/3b59050fe6a3d8c2ac433e4a32c00fa5f3fd48f2) gui tests: phone-web's tab check reads a page's tab, not a fold (#9491) | 测试 |
| [#9489](https://github.com/yetone/magpie/issues/9489) | websearch-places 的“off, Settings says so first”子测试先等 Settings 第二次绘制完成再截图，WebKit 不再报 Element is not attached。 | [`39d93c4c`](https://github.com/yinwu01/magpie/commit/39d93c4c01a2c24241d6729020e1d5b82438c7bd) gui tests: websearch-places waits for Settings' second draw (#9489) | 测试 |
| [#9486](https://github.com/yetone/magpie/issues/9486) | zenKeyServer 在开始和结束时清空进程级的 rest，前面测试留下的 Go 429 rest 不再让后面的 Zen free 测试收到 429。 | [`35bb0cca`](https://github.com/yinwu01/magpie/commit/35bb0ccabd74dd96c25003172b9127d19f960db8) gateway tests: zenKeyServer leaves no Go rest behind (#9486) | 测试 |
| [#9327](https://github.com/yetone/magpie/issues/9327) | library-commands-import 在 Chromium ja 420 下先把第 5 行滚进列表可见区再点它的勾选框，不再点到列表下方的说明行。 | [`971da574`](https://github.com/yinwu01/magpie/commit/971da5746c0be6ccc5396e5c66a0c0fc5767afdc) gui tests: library-commands-import scrolls row 4 into view to press it (#9327) | 测试 |
| [#9285](https://github.com/yetone/magpie/issues/9285) | routing-plan-bar-total 改用共享的 recordNavigationErrors，WebKit 中被导航打断的 /api/groups/saved 读取不再算作页面错误。 | [`2db8ac7b`](https://github.com/yinwu01/magpie/commit/2db8ac7b61c763da5beb2eb7f93005f79bb6d25c) gui tests: routing-plan-bar-total lets off WebKit's cut-off read (#9285) | 测试 |
| [#9173](https://github.com/yetone/magpie/issues/9173) | update-hide 的页面错误改走 reader.cjs 的 recordNavigationErrors，WebKit 在重载时被截断的读取报告不再让测试变红。 | [`7457fc0b`](https://github.com/yinwu01/magpie/commit/7457fc0b94034df63c70c0eaab526b1bebff433a) gui tests: update-hide lets off WebKit's cut-off read on reload (#9173) | 测试 |
| [#8731](https://github.com/yetone/magpie/issues/8731) | TestToolMemoryThroughTheGateway 改为检查网关从未发出 roots/list，不再用 2.5s 时限，负载高时不再误报。 | [`cb1b1b93`](https://github.com/yinwu01/magpie/commit/cb1b1b9345ab3f6686ddb37c28f0c4e62f5e7fb7) cli tests: the memory test fails on a roots/list ask, not on the clock (#8731) | 测试 |
| [#8715](https://github.com/yetone/magpie/issues/8715) | TestMoveCodexThreads 的 hot rollout 时间戳设在一小时后，负载下运行变慢也仍算最近写入，不再被移动。 | [`3eca489e`](https://github.com/yinwu01/magpie/commit/3eca489e3404cda9965b3ed8261139a522ab5a30) sessions tests: a hot Codex rollout stays recent under load (#8715) | 测试 |
| [#8706](https://github.com/yetone/magpie/issues/8706) | TestPluginPageReadsWhatItDeclared 的限流检查不再依赖两次请求落在同一秒内，负载下也稳定。 | [`b5137178`](https://github.com/yinwu01/magpie/commit/b5137178cc92de2b3fee04bc2c18a574326769e0) gui tests: TestPluginPageReadsWhatItDeclared's 429 holds for a late set (#8706) | 测试 |
| [#8703](https://github.com/yetone/magpie/issues/8703) | model-test-why 按名称查找模型芯片右键菜单里的测试项和复制 ID 项，不再数菜单项总数。 | [`5334b5ff`](https://github.com/yinwu01/magpie/commit/5334b5fff23fb993240c6f87f7feaaf18096a419) gui tests: model-test-why finds the chip menu's items by name (#8703) | 测试 |

## 之前贴在 issue 里、还没合的提交（15 个）

这些 issue 都还开着。提交没有改动过，今天在 `origin/main` 上重新套用并重跑了各自的测试，都通过。

| Issue | 改了什么 | 提交 | 提交日期 |
| --- | --- | --- | --- |
| [#9375](https://github.com/yetone/magpie/issues/9375) | TestCombinedOutputOwnRuns 在临时目录经过符号链接或路径含空格时仍然通过（今天的 main 上同样条件下会失败）。 | [`f6125f86`](https://github.com/yinwu01/magpie/commit/f6125f8683ca2a416baf4584575e33c61f521742) proc tests: TestCombinedOutputOwnRuns reads pwd whole, links followed (#9375) | 2026-12-07 |
| [#9369](https://github.com/yetone/magpie/issues/9369) | 应用这个提交后，menu-scroll 的两个键盘子测试先等菜单出现再按 ArrowUp，sesscombo.js 晚到 400ms 时两个引擎仍全部通过。 | [`87a9c0ad`](https://github.com/yinwu01/magpie/commit/87a9c0ad66fb92f95f7f11a2cee5473058aa1e34) gui tests: menu-scroll keyboard subtests wait for the menu (#9369) | 2026-12-07 |
| [#9346](https://github.com/yetone/magpie/issues/9346) | Claude 工作目录相关测试按行读取 pwd 写出的目录，临时目录路径含空格时不再被拆成多个词而失败。 | [`8eb7a6d0`](https://github.com/yinwu01/magpie/commit/8eb7a6d04096abdc67f97e86bf2d7e75cb1a3201) gateway tests: a Claude work folder path with spaces is read whole (#9346) | 2026-12-07 |
| [#9201](https://github.com/yetone/magpie/issues/9201) | 在今天的 main 上，routing.css 里四处固定字重改为跟随所选字体的 calc 写法后，font-weight-follows 两个引擎都通过。 | [`8ca1a12b`](https://github.com/yinwu01/magpie/commit/8ca1a12b638bdd0b0d13db905df617603a440882) routing: the coin's sign and a group's history take the chosen font's weight (#9201) | 2026-12-07 |
| [#8680](https://github.com/yetone/magpie/issues/8680) | 此提交把测试里对副本的修改时间设在标记之后一分钟，TestOpenMausBotEditedCopyAndBadIndex 在今天的 main 上由 20 次红 10 次变为 20 次全过。 | [`ff8339c5`](https://github.com/yinwu01/magpie/commit/ff8339c5d5d2aa6d08c8d5cd835a54d77343d84a) library tests: the OpenMausBot edited-copy test dates its edit after the mark (#8680) | 2026-12-02 |
| [#8656](https://github.com/yetone/magpie/issues/8656) | 在今天的 main 上，测试进程里先在 synctest bubble 内配对、再在外面配对时不再因 reset of synctest timer from outside bubble 崩溃，bubble 内的配对也不再让 scratch 一直保留到进程结束。 | [`88810a25`](https://github.com/yinwu01/magpie/commit/88810a256f9d65380ddc329bae5db6428bfc0ed7) usage: no pairing resets a scratch sweep armed in a bubble (#8656) | 2026-12-02 |
| [#8245](https://github.com/yetone/magpie/issues/8245) | Agent 检测的文件系统调用最多等 3 秒，超时按"未知"处理并沿用上次结果，Library、备份、同步和保存配置不再被一个不返回的 open 卡死。 | [`abd7333e`](https://github.com/yinwu01/magpie/commit/abd7333e4fd291753e6a4a9fc2cb22c60153fc5d) agent: a detection whose open never returns answers in a few seconds (#8245) | 2026-12-02 |
| [#8245](https://github.com/yetone/magpie/issues/8245) | 应用此提交后，JetBrains Copilot 检测在 Google 目录下只打开 AndroidStudio* 目录，不再打开 Google/Chrome，Library 页不再因该目录的 open 卡住。 | [`a9c7e136`](https://github.com/yinwu01/magpie/commit/a9c7e136e1fd3511da1ea120be3104f9ed709b1c) agent: the JetBrains Copilot detection opens no other app's folder (#8245) | 2026-11-30 |
| [#8190](https://github.com/yetone/magpie/issues/8190) | 这个提交之后，别的 CODEX_HOME（Cindy 的 codex-home、~/.codex-work 等）的 daemon 不再算进 Codex 行的旧副本数，CODEX_HOME 是链接时本 Home 的 daemon 照常计入；Cindy 自带的 Codex 仍算 1 个。 | [`e2fcc7bf`](https://github.com/yinwu01/magpie/commit/e2fcc7bfc84e4ddf06ad52a7bc6eb42690003be5) agent: the Codex row leaves out another Codex home's daemon (#8190) | 2026-11-30 |
| [#8093](https://github.com/yetone/magpie/issues/8093) | 提交后 oidctest 给每个测试 issuer 独立的 URL 路径，端口被复用时不再沿用前一个 issuer 缓存的公钥和规则，internal/oidc 在 -count=50 下全部通过。 | [`91139acc`](https://github.com/yinwu01/magpie/commit/91139acc78c62f66e34c4c7214e4d5a29792a160) oidc: a test issuer on a reused port is an issuer of its own (#8093) | 2026-11-29 |
| [#5975](https://github.com/yetone/magpie/issues/5975) | TestCappedIsSmall 在两次 GC 后读堆、按 100 份副本取平均，今天 main 上单跑 20 次全过（原测试单跑 20 次红 2 次）。 | [`351297a2`](https://github.com/yinwu01/magpie/commit/351297a27af86ca79fd51ee679e4c8acd3fd26a2) capre: TestCappedIsSmall reads the heap after two collections, over a hundred copies (#5975) | 2026-11-10 |
| [#5968](https://github.com/yetone/magpie/issues/5968) | TestSlowButMovingIsReadWhole 改在 synctest 时钟上运行，机器负载高时不再因 250ms 实际时间不够而读到 0 字节。 | [`f2379b3c`](https://github.com/yinwu01/magpie/commit/f2379b3c4ebf08483a810515c41ff1faba52ef65) stall: the moving-body test runs on a synctest clock (#5968) | 2026-11-10 |
| [#5964](https://github.com/yetone/magpie/issues/5964) | big_image_test.go 的假网关不再记录 image MCP 自己的 toolCalled 上报，4K 按 URL 保存的测试在加锁后只读唯一一条图片请求，上报先到时不再误报红。 | [`e63f730c`](https://github.com/yinwu01/magpie/commit/e63f730cc6339ff1bbd8433021ee719d247bba92) imagemcp: the 4K-by-URL test reads the image request, not a report that came first (#5964) | 2026-11-10 |
| [#5905](https://github.com/yetone/magpie/issues/5905) | 这个提交把测试的检查时限从 200ms 放宽到 2s，并让假下载在时限过后才发后半段，负载高时检查请求不再超时，下载仍比检查时限长；今天的 main 上测试未改、issue 仍开着。 | [`78e56cb0`](https://github.com/yinwu01/magpie/commit/78e56cb00a573f536515230e91341dd8e97f652b) gui: the slow-download test gives the update check room on a loaded machine (#5905) | 2026-11-10 |
| [#5238](https://github.com/yetone/magpie/issues/5238) | TestDshACPSettingsGetTheRoute 和 TestDshStoreMadeOwnerOnly 在 umask 077 下不再把夹具自身的文件权限当作 magpie 的改动，前者不再误报红，后者的第一次权限检查重新生效。 | [`de77aa0e`](https://github.com/yinwu01/magpie/commit/de77aa0ebdc3e7245f49358e02922fe1097e2f27) agent: the dsh tests' own files are 0644 under any umask (#5238) | 2026-11-04 |

## 怎么取

单个提交：每个提交在自己的分支上（表里的链接页面顶部有分支名），例如

```
git fetch https://github.com/yinwu01/magpie fix/9606-tray-wallet-share && git cherry-pick FETCH_HEAD
```

生成时 `origin/main` 在 `2b3a84539c`，表里每个提交都核对过确实在 fork 的对应分支顶端。

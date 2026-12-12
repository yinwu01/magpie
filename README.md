# magpie 补丁清单（yinwu01，2026-12-12 这一轮）

接着 [12-09 那一轮](https://github.com/yinwu01/magpie/tree/patches/2026-12-09) 做的。每行一个提交，都直接基于当时的 `origin/main`，互不依赖。一个提交对应一个 issue。作者 yinwu01，提交里没有别的署名行。

这一轮 15 个提交里 5 个改了产品代码，10 个只改测试；0 个对应用户报的 issue（表里写了报告人），其余是 yetone 自己开的。每个提交的正文写了原因、改法、运行记录和没有试的部分。运行记录一般有三步：旧代码上测试失败，改后通过，手工撤掉修复后再次失败。只改测试的提交里有 3 个，失败是手工强制或注入出来的（不强制时在这台机器上没有出现或没有试），表里各自写明。只在 Linux x86_64 上运行，macOS 和 Windows 没有运行，整套测试没有运行。

上一轮 yetone 指出的两点这一轮照做了：没有提交改 `rowSource`、`logSource` 列表里的文件（#8656）；没有提交改 `index.html` 加载的核心脚本（#6373 的体积预算）。只是让 Go 测试在高负载下多等一会儿的改动这一轮没有做。

## 这一轮的新提交（15 个）

| Issue | 改了什么 | 提交 | 类型 |
| --- | --- | --- | --- |
| [#9902](https://github.com/yetone/magpie/issues/9902) | 插件账号被合并返回的 Responses 流以 response.failed 或 error 结束时，按翻译路径的规则回复（400 带 code 和 param、拒绝不休息账号、限额返回 429 并按重置时间休息），不再一律 502。 | [`4d390a7f`](https://github.com/yinwu01/magpie/commit/4d390a7f843c0813f124a53b0cabe4f7cba1d5eb) gateway: a plugin's gathered Responses failure is told as translated (#9902)<br>分支 `fix/9902-plugin-gathered-fail` | 代码 |
| [#9718](https://github.com/yetone/magpie/issues/9718) | orcaDataDir 在所有系统上都用小写 orca 目录，Linux 上能找到 Orca 及其 Claude Code 账号配置。 | [`eb9fb219`](https://github.com/yinwu01/magpie/commit/eb9fb219069a32449c9baa58cb18b3b32be4396b) agents: Orca's userData folder is appData's lowercase orca (#9718)<br>分支 `fix/9718-orca-lowercase` | 代码 |
| [#9662](https://github.com/yetone/magpie/issues/9662) | DetectedIn 和 DetectedKnown 先启动所有 agent 的检测再统一等待，多个检测同时卡住时总共只等约一个 detectWait（3 秒）。 | [`a2697b95`](https://github.com/yinwu01/magpie/commit/a2697b95e3bc35e4793bc101f19b9321f83f5b41) agent: DetectedIn and DetectedKnown give hung looks one wait (#9662)<br>分支 `fix/9662-detect-one-deadline` | 代码 |
| [#9615](https://github.com/yetone/magpie/issues/9615) | Craft Agents 和 QwenPaw 不再标 NoNames，Provider in model names 设置对它们生效并在 Settings 和行上显示。 | [`aa689c10`](https://github.com/yinwu01/magpie/commit/aa689c10146a329a9ad5514cc3d92868c0cc60a2) agent: Craft Agents and QwenPaw are not NoNames (#9615)<br>分支 `fix/9615-stale-nonames` | 代码 |
| [#7153](https://github.com/yetone/magpie/issues/7153) | 浅色主题的 --faint 和 --muted 在所有浅色底色上对比度都达到 4.5:1，且保持 fg-2 > muted > faint 的层级。 | [`c901a89b`](https://github.com/yinwu01/magpie/commit/c901a89b27242ba9f0017522aca33e43485e0546) gui: light quiet text at 4.5:1 on every light ground (#7153)<br>分支 `fix/7153-light-quiet-text-r2` | 代码 |
| [#9802](https://github.com/yetone/magpie/issues/9802) | phone-more-all 按顺序核对 Library 在有 agent 时的 13 个标签（含 context-mode），不再要求 12 个。 | [`bbe93b15`](https://github.com/yinwu01/magpie/commit/bbe93b15a89cf9bb10e29cc40bdb82b5796cbea2) gui tests: phone-more-all expects the Library's 13 tabs with an agent (#9802)<br>分支 `fix/9802-library-tab-count` | 测试 |
| [#9801](https://github.com/yetone/magpie/issues/9801) | own-signin-remove 的“排在另一个后面”用例现在按 bcb4f8397 的设计，期望 magpie 的首个在用账号有“移除”按钮；tests/README.md 对应条目同步。 | [`3bfa7eee`](https://github.com/yinwu01/magpie/commit/3bfa7eee1f6d49dc9cde17e642d17eb7fb464b9c) gui tests: own-signin-remove expects Remove on magpie's first account (#9801)<br>分支 `fix/9801-own-signin-remove` | 测试 |
| [#9794](https://github.com/yetone/magpie/issues/9794) | cli-update-admin 的 needs_admin 夹具带上 via: "npm"，与真实接口一致，被拒的更新提示 npm 的建议，两个引擎都通过。 | [`fd9ffd14`](https://github.com/yinwu01/magpie/commit/fd9ffd14415470a45416e4199b8e9140c5ffb5f9) gui tests: cli-update-admin's declined update gets npm's advice (#9794)<br>分支 `fix/9794-admin-fixture-via` | 测试 |
| [#9757](https://github.com/yetone/magpie/issues/9757) | model-rate 测试改用 reader.cjs 的 recordNavigationErrors，WebKit 在跳转时中断的 /api/groups/saved 读取不再让它变红。 失败是手工强制出来的；不强制时在这台机器上没有出现或没有试，做法见提交正文。 | [`fa1c5c56`](https://github.com/yinwu01/magpie/commit/fa1c5c564482dc2c2272366ffcc499605fc16824) gui tests: model-rate lets off WebKit's cut-off saved read (#9757)<br>分支 `fix/9757-model-rate-cutoff` | 测试 |
| [#9755](https://github.com/yetone/magpie/issues/9755) | group-context-off 测试改用 reader.cjs 的 recordNavigationErrors，WebKit 在重载时切断的 /api 读取不再算页面错误。 失败是手工强制出来的；不强制时在这台机器上没有出现或没有试，做法见提交正文。 | [`2c35a2f3`](https://github.com/yinwu01/magpie/commit/2c35a2f3cc4b4ab251e5be90fe17e32ba3860b83) gui tests: group-context-off lets off WebKit's cut-off reads (#9755)<br>分支 `fix/9755-group-context-off` | 测试 |
| [#9751](https://github.com/yetone/magpie/issues/9751) | TestQuotaShelfFor 在开始和 t.Cleanup 中清掉 quota-shelf-user 的 Claude 限额记录，-count 多轮不再变红。 | [`7740fe37`](https://github.com/yinwu01/magpie/commit/7740fe370761acfe2c5d4953589614ebb9161ed1) gateway tests: TestQuotaShelfFor forgets its account's limits (#9751)<br>分支 `fix/9751-quota-shelf-reset` | 测试 |
| [#9643](https://github.com/yetone/magpie/issues/9643) | 六个测试文件里的七处读取改为等 POST 的回复之后再读测试自己记下的请求记录，不再在请求刚发出时读。原样的 main 上不强制时偶尔失败（40 个子测试里 1 个、80 个里 3 个）；把记录强制推迟 300ms 后七处都失败，改后都通过。 | [`4938b7f2`](https://github.com/yinwu01/magpie/commit/4938b7f226b398234904315a81f1b03c3cf163cc) gui tests: a post's record is read once the post is answered (#9643)<br>分支 `fix/9643-fallback-save-answered` | 测试 |
| [#9185](https://github.com/yetone/magpie/issues/9185) | routing-group-members-rest 在一次 page.evaluate 里查找并读取分组卡片，卡片重绘后不再读到已脱离文档的旧节点。 | [`371e7baf`](https://github.com/yinwu01/magpie/commit/371e7baf3dc4aaa4090ac708f8bbc7ede05297e6) gui tests: members-rest finds and reads cards in one evaluate (#9185)<br>分支 `fix/9185-members-rest-reload` | 测试 |
| [#8725](https://github.com/yetone/magpie/issues/8725) | gateway-key-models 测试在 WebKit 滚轮滚动停下后再记录页面位置，不再误报打开菜单移动了页面。 | [`5f079e50`](https://github.com/yinwu01/magpie/commit/5f079e5082713bd68dc22bc1b05e4764619d038b) gui tests: gateway-key-models reads the page after WebKit's wheel stops (#8725)<br>分支 `fix/8725-menu-page-shift-r2` | 测试 |
| [#6777](https://github.com/yetone/magpie/issues/6777) | gui 包的测试结束时 webPage 仍被置位就让整轮运行失败，取代原来按源码文本查找 Handler(webHost{ 的守卫；main 上仍漏置位的登录测试改走 webPageHandler。 失败是手工强制出来的；不强制时在这台机器上没有出现或没有试，做法见提交正文。 | [`f67ea573`](https://github.com/yinwu01/magpie/commit/f67ea57320f367a4054d136c3fcd35c92c071fae) gui tests: webPage left set by a test turns the run red (#6777)<br>分支 `fix/6777-webpage-left` | 测试 |

## 12-09 那一页上还没合的提交（18 个）

提交都没有改动过。“还能直接套用”是指 12-12 16:54Z 用 `git merge-tree` 把提交和 `origin/main` `3e5d6c017b` 合并，没有冲突；没有重新运行测试。

| Issue | 提交 | 现在的情况 |
| --- | --- | --- |
| [#9486](https://github.com/yetone/magpie/issues/9486) | [`35bb0cca`](https://github.com/yinwu01/magpie/commit/35bb0ccabd74dd96c25003172b9127d19f960db8) gateway tests: zenKeyServer leaves no Go rest behind (#9486)<br>分支 `fix/9486-go-rest-cleanup` | 12-12 Dopetaiga 在帖子里贴了自己的补丁（分支 fix/9486-isolate-zen-free-test-rests，同样只改 zenfree_key_test.go）；两个取一个即可。 还能直接套用。 |
| [#8656](https://github.com/yetone/magpie/issues/8656) | [`0e6d759b`](https://github.com/yinwu01/magpie/commit/0e6d759b04449b33c62e18b4a9de9f5eff267115) usage: no pairing resets a scratch sweep armed in a bubble (#8656)<br>分支 `fix/8656-scratch-sweep-bubble-r2` | yetone 12-10 在帖子里写了：审过，Windows 和 Linux 上旧代码失败、新代码通过；它要改 request_page.go（rowSource 列表里的文件），会让每个用户重建一次请求缓存，等下一次请求缓存换键（#9673）时再合。 还能直接套用。 |
| [#6373](https://github.com/yetone/magpie/issues/6373) | [`1f5bd869`](https://github.com/yinwu01/magpie/commit/1f5bd869c52329ad764632170ac7a341104f6d68) gui: first Details loads agentwindow.js before it measures (#6373)<br>分支 `fix/6373-details-row-early` | yetone 12-10 在帖子里写了：审过并移植到了分支 coffemon-1209-C-6373；它让 app.js 多 99 字节代码，超出 TestCoreScriptBudget，等 app.js 有代码移出去之后再合。 还能直接套用。 |
| [#9623](https://github.com/yetone/magpie/issues/9623) | [`64f34858`](https://github.com/yinwu01/magpie/commit/64f34858afa4e1ced7ef4277cafb358c64b0fd98) provider tests: twoAccountPlugin's hosts sync no catalog under probeRows (#9623)<br>分支 `fix/9623-seed-catalog` | 还能直接套用。 |
| [#9475](https://github.com/yetone/magpie/issues/9475) | [`203af32b`](https://github.com/yinwu01/magpie/commit/203af32bc45fcb416262b2b610b2b46a83ed6c0f) plugin tests: a slow Bun start overlaps the sign-in test's start hold (#9475)<br>分支 `fix/9475-signin-hook-wait` | 还能直接套用。 |
| [#9470](https://github.com/yetone/magpie/issues/9470) | [`8bdf847e`](https://github.com/yinwu01/magpie/commit/8bdf847e9cf00c50ca855909c4f8ad597f1d72e8) gateway tests: the #2718 rest tests wait for their own reading (#9470)<br>分支 `fix/9470-refusal-rest-hook` | 还能直接套用。 |
| [#9346](https://github.com/yetone/magpie/issues/9346) | [`8eb7a6d0`](https://github.com/yinwu01/magpie/commit/8eb7a6d04096abdc67f97e86bf2d7e75cb1a3201) gateway tests: a Claude work folder path with spaces is read whole (#9346)<br>分支 `fix/9346-workdir-spaces` | 还能直接套用。 |
| [#8975](https://github.com/yetone/magpie/issues/8975) | [`88479d95`](https://github.com/yinwu01/magpie/commit/88479d958f859815d4360005ad1f72292b6f3484) gateway tests: TestClaudeSilentTurnFails waits from the turn's end (#8975)<br>分支 `fix/8975-silent-turn-wait` | 还能直接套用。 |
| [#8797](https://github.com/yetone/magpie/issues/8797) | [`4cf2f758`](https://github.com/yinwu01/magpie/commit/4cf2f75872b8f27c3472542ce76401d8ce4e4002) provider tests: TestAllowancesCountFromTheReading waits for its reading (#8797)<br>分支 `fix/8797-allowance-reading` | 还能直接套用。 |
| [#8720](https://github.com/yetone/magpie/issues/8720) | [`d53a5b6a`](https://github.com/yinwu01/magpie/commit/d53a5b6a001c67f1f65fd39967b2abc2a3e8a4b6) gateway tests: hook tests ask once the plugin host has loaded the hooks (#8720)<br>分支 `fix/8720-async-hook-recall` | 还能直接套用。 |
| [#8719](https://github.com/yetone/magpie/issues/8719) | [`a4e2d736`](https://github.com/yinwu01/magpie/commit/a4e2d736cb217883a5f2147238c450dc0eb5b015) gateway tests: a Codex list test's first ask waits for its fake backend (#8718, #8719)<br>分支 `fix/8719-codex-list-wait` | 还能直接套用。 |
| [#8715](https://github.com/yetone/magpie/issues/8715) | [`3eca489e`](https://github.com/yinwu01/magpie/commit/3eca489e3404cda9965b3ed8261139a522ab5a30) sessions tests: a hot Codex rollout stays recent under load (#8715)<br>分支 `fix/8715-hot-rollout-stamp` | 还能直接套用。 |
| [#8714](https://github.com/yetone/magpie/issues/8714) | [`52e5c27d`](https://github.com/yinwu01/magpie/commit/52e5c27db91453b7816ad90ebbe63fdc86d08e0d) gateway tests: within waits for the state, no five-second bar (#8714)<br>分支 `fix/8714-chat-page-wait` | 还能直接套用。 |
| [#8707](https://github.com/yetone/magpie/issues/8707) | [`ee581dbd`](https://github.com/yinwu01/magpie/commit/ee581dbd186a5533093e81795e6ae0bbf83716cf) provider tests: the header test's second card is inside the usage floor (#8707)<br>分支 `fix/8707-header-usage-clock` | 还能直接套用。 |
| [#7906](https://github.com/yetone/magpie/issues/7906) | [`63bb60cf`](https://github.com/yinwu01/magpie/commit/63bb60cff96afff4eeeb2cb31b226cf6088fc5bc) plugin tests: the deadline test gives a loaded providers call room (#7906)<br>分支 `fix/7906-host-startup-budget` | 还能直接套用。 |
| [#6890](https://github.com/yetone/magpie/issues/6890) | [`140cc0bf`](https://github.com/yinwu01/magpie/commit/140cc0bfdcae9e4ccb8cc0c6a134991b7c197aad) gateway tests: drawings' heap measured in a process of their own (#6890)<br>分支 `fix/6890-image-heap-test` | 还能直接套用。 |
| [#6213](https://github.com/yetone/magpie/issues/6213) | [`d8661f27`](https://github.com/yinwu01/magpie/commit/d8661f27ed5e2da6b111ba06bb5afff531c361d0) sessions tests: the /cd kept-parse test never edits a parse a save reads (#6213)<br>分支 `fix/6213-cd-test-save` | 还能直接套用。 |
| [#5238](https://github.com/yetone/magpie/issues/5238) | [`de77aa0e`](https://github.com/yinwu01/magpie/commit/de77aa0ebdc3e7245f49358e02922fe1097e2f27) agent: the dsh tests' own files are 0644 under any umask (#5238)<br>分支 `fix/5238-dsh-umask` | 还能直接套用。 |

## 怎么取

每个提交在自己的分支上（表里写了分支名），例如

```
git fetch https://github.com/yinwu01/magpie fix/9902-plugin-gathered-fail && git cherry-pick FETCH_HEAD
```

生成时 `origin/main` 在 `3e5d6c017b`，表里每个提交都核对过确实在 fork 的对应分支顶端。

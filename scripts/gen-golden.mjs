// Regenerates testdata/cases.json golden outputs with the JS engine.
// The Go port (internal/pseudo) must reproduce every golden byte-for-byte;
// both suites read the same fixture file.
//
// Usage: node scripts/gen-golden.mjs

import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { render, ENGINE_VERSION, ALGORITHM_VERSION } from '../cmd/server/assets/js/engine.js';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

const definitions = [
  ['plain-r1', '新建文档', 1],
  ['plain-r125', '新建文档', 1.25],
  ['plain-r15', '新建文档', 1.5],
  ['plain-r2', '新建文档', 2],
  ['save-shortcut-r15', '保存（Ctrl+S）', 1.5],
  ['save-shortcut-r2', '保存（Ctrl+S）', 2],
  ['two-shortcuts-r2', '保存（Ctrl+S）后关闭（Ctrl+W）', 2],
  ['crossplatform-shortcut-r2', '在 macOS 上使用 Ctrl/Cmd+S 保存', 2],
  ['variables-r2', '欢迎回来，{userName}！你有 {count} 条未读消息。', 2],
  ['mustache-r2', '项目 {{projectName}} 已有 {{count}} 条变更', 2],
  ['printf-r2', '已完成 %1$d / %2$d 项（%3$.0f%%）', 2],
  ['html-link-r2', '查看<a href="https://example.com/help">帮助中心</a>了解更多', 2],
  ['md-link-r15', '阅读[伪本地化指南](https://example.com/pseudo)获取帮助', 1.5],
  ['url-r2', '状态页 https://status.example.com/health 可访问', 2],
  ['glyph-shortcut-r15', '复制 ⌘C 或 Ctrl+C', 1.5],
  ['fkeys-r2', '刷新 F5 或按 Esc 取消', 2],
  ['punct-key-r2', '打开设置（Ctrl+,）', 2],
  ['icu-brace-r2', '{n, plural, one {# 个文件} other {# 个文件}}', 2],
  ['mixed-r3', '欢迎 {userName}，点<a href="https://example.com">这里</a>或按 Ctrl+Enter 提交', 3],
  ['long-notice-r3', '伪本地化预览会把界面字符串按所选膨胀比例确定性地拉长，用来提前发现按钮、菜单、标签页和对话框中被截断或换行异常的控件；所有变量、链接地址与键盘快捷键都保持原样。', 3],
  ['extreme-r8', '极端长度下仍要定位被截断的控件', 8],
];

const cases = definitions.map(([name, source, ratio]) => {
  const result = render(source, { ratio });
  if (!result.text) throw new Error(`empty golden for ${name}`);
  return { name, source, ratio, golden: result.text, fingerprint: result.fingerprint };
});

const fixture = {
  format: 'pseudoloc-golden-cases',
  algorithmVersion: ALGORITHM_VERSION,
  engineVersionJs: ENGINE_VERSION,
  generatedBy: 'scripts/gen-golden.mjs',
  cases,
};

writeFileSync(join(root, 'testdata', 'cases.json'), `${JSON.stringify(fixture, null, 2)}\n`, 'utf8');
console.log(`wrote ${cases.length} golden cases to testdata/cases.json`);

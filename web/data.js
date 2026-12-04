// Five-language sample bundle. Maps are unordered by design: the Go engine
// joins resource keys semantically, so different key order per locale still
// aligns correctly.
window.SAMPLE_DATA = {
  baseLocale: "en",
  lengthWarnPct: 30,
  locales: [
    {
      locale: "en",
      name: "English",
      rtl: false,
      items: {
        greeting: "Hello {{name}}, welcome to {{app}}",
        logout: "Log out",
        items_count: "You have {count} new messages",
        progress: "Upload is %1$d%% complete, %2$d seconds left",
        long_notice: "This is a deliberately long English notice used to demonstrate the length difference warning.",
      },
    },
    {
      locale: "zh",
      name: "中文",
      rtl: false,
      items: {
        long_notice: "这是一条很长的中文提示。",
        greeting: "你好 {{name}}，欢迎使用 {{app}}",
        items_count: "您有 {count} 条新消息",
        progress: "上传已完成 %1$d%%，剩余 %2$d 秒",
      },
    },
    {
      locale: "ja",
      name: "日本語",
      rtl: false,
      items: {
        greeting: "こんにちは {{name}}、{{app}} へようこそ",
        logout: "ログアウト",
        items_count: "{count} 件の新着メッセージがあります",
        progress: "アップロードは %1$d%% 完了、残り %2$d 秒",
        long_notice: "長い通知",
      },
    },
    {
      locale: "ar",
      name: "العربية",
      rtl: true,
      items: {
        progress: "اكتمل الرفع %1$d%%، بقي %2$d ثانية",
        greeting: "مرحبا {{name}}",
        logout: "تسجيل الخروج",
        items_count: "لديك {count} رسائل جديدة",
      },
    },
    {
      locale: "he",
      name: "עברית",
      rtl: true,
      items: {
        greeting: "שלום {{name}}, ברוכים הבאים אל {{app}}",
        logout: "התנתקות",
        items_count: "יש לך {count} הודעות חדשות",
        progress: "ההעלאה %1$d%% הושלמה, נותרו %2$d שניות",
        long_notice: "זוהי הודעה ארוכה בעברית לבדיקת השוואת אורכים.",
      },
    },
  ],
  terms: [
    {
      id: "logout",
      source: "Log out",
      caseSensitive: false,
      translations: { zh: "退出登录", ja: "ログアウト", ar: "تسجيل الخروج", he: "התנתקות" },
    },
    {
      id: "messages",
      source: "messages",
      caseSensitive: false,
      translations: { zh: "消息", ja: "メッセージ", ar: "رسائل", he: "הודעות" },
    },
  ],
};

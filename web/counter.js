const refreshIntervalMs = 5000;

const describeTotalAmount = (totalAmountJpy) =>
  totalAmountJpy === 0
    ? "まだ誰も払っていない。"
    : `これまでに ${totalAmountJpy.toLocaleString("ja-JP")} 円が支払われた。`;

const totalAmount = document.getElementById("total-amount");

const showLatestTotalAmount = async () => {
  const response = await fetch("/api/counter");

  if (response.ok) {
    const { totalAmountJpy } = await response.json();
    const description = describeTotalAmount(totalAmountJpy);

    // 同じ文言では書き換えない。output は読み上げの対象で、変わっていない数字を 5 秒ごとに読み上げさせるおそれがある。
    if (totalAmount.textContent !== description) {
      totalAmount.textContent = description;
    }
  }
};

const untilVisible = () =>
  document.hidden
    ? new Promise((resolve) => document.addEventListener("visibilitychange", resolve, { once: true }))
    : Promise.resolve();

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// setInterval にしない。応答が間隔より遅いときに、前の読み込みが終わる前に次が重なる。
const keepTotalAmountFresh = async () => {
  for (;;) {
    // 見えていないタブでは読み直さない。開いたままのタブ 1 つで、CloudFront の月の利用枠（100 万リクエスト）の半分を使う。
    await untilVisible();
    // 読めなかったときに止めない。一度の失敗で、開いている間ずっと古い数字のままになる。
    await showLatestTotalAmount().catch(() => {});
    await sleep(refreshIntervalMs);
  }
};

keepTotalAmountFresh();

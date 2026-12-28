const describeTotalAmount = (totalAmountJpy) =>
  totalAmountJpy === 0
    ? "まだ誰も払っていない。"
    : `これまでに ${totalAmountJpy.toLocaleString("ja-JP")} 円が支払われた。`;

const response = await fetch("/api/counter");

if (response.ok) {
  const { totalAmountJpy } = await response.json();

  document.getElementById("total-amount").textContent = describeTotalAmount(totalAmountJpy);
}

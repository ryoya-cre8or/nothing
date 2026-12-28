const response = await fetch("/api/counter");

if (response.ok) {
  const { members, totalAmountJpy } = await response.json();

  document.getElementById("members").textContent = members.toLocaleString("ja-JP");
  document.getElementById("total-amount-jpy").textContent = totalAmountJpy.toLocaleString("ja-JP");
}

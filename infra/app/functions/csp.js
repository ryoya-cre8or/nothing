// 'unsafe-inline' と 'unsafe-eval' を足さない。足すと、ページに紛れ込んだスクリプトも動き、決済の画面を守る意味が無くなる。
// Stripe の行き先を https://*.stripe.com にまとめない。Stripe が挙げている行き先だけを通す。
const policy = [
  "default-src 'self'",
  "script-src 'self' https://js.stripe.com https://*.js.stripe.com",
  "frame-src https://js.stripe.com https://*.js.stripe.com https://hooks.stripe.com",
  "connect-src 'self' https://api.stripe.com",
  "base-uri 'none'",
  "form-action 'self'",
  "frame-ancestors 'none'",
  "object-src 'none'",
].join("; ");

function handler(event) {
  const response = event.response;
  response.headers["content-security-policy"] = { value: policy };
  return response;
}

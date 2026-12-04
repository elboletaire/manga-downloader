// Evaluates one expression in the Android app's WebView, through the devtools port
// capture.sh forwards (debug builds turn WebView debugging on), and prints its value.
//
// usage: node cdp.mjs <port> <expression>
const [port, expression] = process.argv.slice(2);
const pages = await (await fetch(`http://localhost:${port}/json`)).json();
const page = pages.find((p) => p.type === 'page');
if (page === undefined) {
  console.error('no page on the devtools port');
  process.exit(1);
}
const ws = new WebSocket(page.webSocketDebuggerUrl);
await new Promise((resolve, reject) => {
  ws.onopen = resolve;
  ws.onerror = reject;
});
ws.send(JSON.stringify({ id: 1, method: 'Runtime.evaluate', params: { expression, awaitPromise: true, returnByValue: true } }));
ws.onmessage = (m) => {
  const { result } = JSON.parse(m.data);
  if (result?.exceptionDetails) {
    console.error(result.exceptionDetails.text);
    process.exitCode = 1;
  } else {
    console.log(JSON.stringify(result?.result?.value));
  }
  ws.close();
};

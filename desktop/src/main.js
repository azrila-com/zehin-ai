const { invoke } = window.__TAURI__.core

const status = document.querySelector("#status")
const form = document.querySelector("#form")
const input = document.querySelector("#address")
const error = document.querySelector("#error")
const button = form.querySelector("button")

form.addEventListener("submit", (event) => {
  event.preventDefault()
  connect(input.value.trim())
})

invoke("saved_address").then((address) => {
  if (address && location.hash !== "#change") return connect(address)

  input.value = address ?? ""
  ask("")
})

async function connect(typed) {
  const address = typed.includes("://") ? typed : `https://${typed}`

  input.value = address
  button.disabled = true
  status.textContent = `Connecting to ${address}…`

  try {
    await fetch(address, { mode: "no-cors", signal: AbortSignal.timeout(10000) })
    await invoke("connect", { address })
  } catch (failure) {
    ask(
      typeof failure === "string"
        ? failure
        : `Zehin AI cannot reach ${address}. Check the address and your connection.`,
    )
  }
}

function ask(message) {
  error.textContent = message
  button.disabled = false
  status.hidden = true
  form.hidden = false
  input.focus()

  invoke("show_window")
}

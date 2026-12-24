type Target = { message?: string; thread?: string; parent?: string }

export async function upload(project: string, file: File, target: Target) {
  const address = new URL(`/api/projects/${project}/files/${crypto.randomUUID()}`, location.origin)
  address.searchParams.set("name", file.name)

  for (const [name, value] of Object.entries(target)) {
    if (value) address.searchParams.set(name, value)
  }

  const response = await fetch(address, {
    method: "PUT",
    body: file,
    headers: { "Content-Type": file.type || "application/octet-stream" },
  })

  return response.ok ? "" : await response.text()
}

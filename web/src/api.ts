import createFetchClient from "openapi-fetch"
import createClient from "openapi-react-query"
import type { components, paths } from "./api.gen"

type Schemas = components["schemas"]

export type Device = Schemas["Device"]
export type Provider = Schemas["Provider"]
export type Combination = Schemas["Combination"]
export type Project = Schemas["Project"]
export type Message = Schemas["Message"]
export type Mention = Schemas["Mention"]
export type Quote = Schemas["Quote"]
export type Chat = Schemas["Chat"]
export type Step = Schemas["Step"]
export type Thread = Schemas["Thread"]
export type ThreadView = Schemas["ThreadView"]
export type Request = Schemas["Request"]
export type Note = Schemas["Note"]
export type File = Schemas["File"]
export type Entry = Schemas["Entry"]
export type Connector = Schemas["Connector"]
export type Account = Schemas["Account"]
export type Task = Schemas["Task"]
export type Permission = Schemas["Permission"]
export type Versions = Schemas["Versions"]
export type Release = NonNullable<Schemas["Release"]>
export type Wizard = Schemas["Session"]["wizard"]

export const api = createClient(createFetchClient<paths>())

export const session = api.queryOptions("get", "/api/session")
export const devices = api.queryOptions("get", "/api/devices")
export const providers = api.queryOptions("get", "/api/providers")
export const combinations = api.queryOptions("get", "/api/combinations")
export const projects = api.queryOptions("get", "/api/projects")
export const inbox = api.queryOptions("get", "/api/inbox")
export const connectors = api.queryOptions("get", "/api/connectors")
export const accounts = api.queryOptions("get", "/api/accounts")
export const version = api.queryOptions("get", "/api/version")

export function projectOf(project: string) {
  return api.queryOptions("get", "/api/projects/{project}", { params: { path: { project } } })
}

export function chat(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/chat", { params: { path: { project } } })
}

export function threads(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/threads", { params: { path: { project } } })
}

export function threadOf(project: string, thread: string) {
  return api.queryOptions("get", "/api/projects/{project}/threads/{thread}", { params: { path: { project, thread } } })
}

export function stepOf(project: string, step: string) {
  return api.queryOptions("get", "/api/projects/{project}/steps/{step}", { params: { path: { project, step } } })
}

export function tasks(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/tasks", { params: { path: { project } } })
}

export function knowledge(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/context", { params: { path: { project } } })
}

export function connections(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/connections", { params: { path: { project } } })
}

export function access(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/access", { params: { path: { project } } })
}

export function isSignedOut(error: unknown) {
  return (error as { status?: number } | null)?.status === 401
}

export function messageOf(error: unknown) {
  return (error as { detail?: string } | null)?.detail ?? "The server could not complete the request."
}

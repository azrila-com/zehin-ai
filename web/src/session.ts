import { useQueryClient } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { api } from "./api"

export function useSignOut() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  return api.useMutation("delete", "/api/session", {
    onSuccess: () => {
      queryClient.clear()
      navigate({ to: "/sign-in" })
    },
  })
}

/**
 * The app's QueryClient. One rule lives here for every screen: a 401 after sign-in means the server session ended
 * (signed out elsewhere, ended in «Сеанси», expired after 7 days), so the cached session is dropped and the routes
 * send the person to /login (they come back to the same page after signing in). A 401 while nobody is signed in
 * (a wrong password or passkey) changes nothing.
 */

import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "@/platform/api/client";

export const SESSION_KEY = ["session"] as const;

export function createAppQueryClient(): QueryClient {
  // Called only after the client exists (the caches report errors of queries it runs).
  const onAuthError = (err: unknown) => {
    if (!(err instanceof ApiError) || err.status !== 401) return;
    if (!client.getQueryData(SESSION_KEY)) return;
    client.setQueryData(SESSION_KEY, null);
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== SESSION_KEY[0] });
  };
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError: onAuthError }),
    mutationCache: new MutationCache({ onError: onAuthError }),
    defaultOptions: {
      queries: {
        refetchOnWindowFocus: false,
        retry: 1,
      },
    },
  });
  return client;
}

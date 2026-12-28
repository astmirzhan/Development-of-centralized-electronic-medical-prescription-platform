import { useEffect, useState } from "react";
import { api, ApiRequestError } from "./client";

type Result<T> = { path: string; data?: T; error?: string };

/**
 * Loads a list. The old data stays until the next answer, so the page does not jump.
 * Another version loads the same path again.
 */
export function useApi<T>(path: string, version = 0) {
  const [result, setResult] = useState<Result<T>>();
  const [attempt, setAttempt] = useState(0);
  const loading = result?.path !== path;

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    api
      .get<T>(path, signal)
      .then(
        (data): Result<T> => ({ path, data }),
        (cause): Result<T> => ({ path, error: errorMessage(cause) }),
      )
      .then((next) => {
        // A slow answer to an old search must not replace the newer one.
        if (!signal.aborted) setResult(next);
      });
    return () => controller.abort();
  }, [path, attempt, version]);

  function reload() {
    setResult((current) => (current?.data ? current : undefined));
    setAttempt((current) => current + 1);
  }

  return { data: result?.data, error: loading ? undefined : result.error, loading, reload };
}

function errorMessage(cause: unknown) {
  if (cause instanceof ApiRequestError && cause.status === 403) {
    // The token keeps the roles from the moment it was issued.
    return "Your roles have changed. Sign out and sign in again.";
  }
  return "Could not load the list. Check your connection.";
}

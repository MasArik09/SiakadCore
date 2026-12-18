"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import {
  QueryClient,
  QueryClientProvider,
  useQueryClient,
} from "@tanstack/react-query";
import type { AuthSession } from "@/lib/types";

const STORAGE_KEY = "siakadcore_session_v1";

interface AuthContextValue {
  session: AuthSession | null;
  hydrated: boolean;
  setSession: (next: AuthSession) => void;
  clearSession: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

function AuthStateProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [session, setSessionState] = useState<AuthSession | null>(null);
  const [hydrated, setHydrated] = useState(false);

  useEffect(() => {
    try {
      const raw = window.localStorage.getItem(STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw) as AuthSession;
        if (parsed?.tokens?.access_token && parsed?.tenant?.id) {
          setSessionState(parsed);
        }
      }
    } catch {
      window.localStorage.removeItem(STORAGE_KEY);
    } finally {
      setHydrated(true);
    }
  }, []);

  const setSession = useCallback(
    (next: AuthSession) => {
      // Clear cached tenant queries immediately so stale cross-tenant rows never flash.
      queryClient.clear();
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      setSessionState(next);
    },
    [queryClient]
  );

  const clearSession = useCallback(() => {
    queryClient.clear();
    window.localStorage.removeItem(STORAGE_KEY);
    setSessionState(null);
  }, [queryClient]);

  return (
    <AuthContext.Provider
      value={{ session, hydrated, setSession, clearSession }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function AppProviders({ children }: { children: ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            retry: 1,
            refetchOnWindowFocus: false,
            staleTime: 10_000,
          },
        },
      })
  );

  return (
    <QueryClientProvider client={queryClient}>
      <AuthStateProvider>{children}</AuthStateProvider>
    </QueryClientProvider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside AppProviders");
  }
  return ctx;
}

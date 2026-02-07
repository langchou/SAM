import {
  createContext,
  useContext,
  useState,
  useCallback,
  useEffect,
  type ReactNode,
} from 'react';
import { login as apiLogin, register as apiRegister } from '../api/auth';
import type { LoginRequest, RegisterRequest } from '../api/types';

interface AuthState {
  isAuthenticated: boolean;
  userEmail: string | null;
  userRole: string | null;
}

interface AuthContextValue extends AuthState {
  login: (data: LoginRequest) => Promise<void>;
  register: (data: RegisterRequest) => Promise<void>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

function parseJwtPayload(token: string): Record<string, unknown> | null {
  try {
    const base64Url = token.split('.')[1];
    if (!base64Url) return null;
    const base64 = base64Url.replace(/-/g, '+').replace(/_/g, '/');
    const json = atob(base64);
    return JSON.parse(json);
  } catch {
    return null;
  }
}

function getInitialState(): AuthState {
  const token = localStorage.getItem('access_token');
  if (!token) {
    return { isAuthenticated: false, userEmail: null, userRole: null };
  }
  const payload = parseJwtPayload(token);
  if (!payload) {
    return { isAuthenticated: false, userEmail: null, userRole: null };
  }
  const exp = payload.exp as number | undefined;
  if (exp && exp * 1000 < Date.now()) {
    localStorage.removeItem('access_token');
    localStorage.removeItem('refresh_token');
    return { isAuthenticated: false, userEmail: null, userRole: null };
  }
  return {
    isAuthenticated: true,
    userEmail: (payload.email as string) ?? null,
    userRole: (payload.role as string) ?? null,
  };
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>(getInitialState);

  // Check token expiry on mount.
  useEffect(() => {
    const token = localStorage.getItem('access_token');
    if (!token) return;
    const payload = parseJwtPayload(token);
    if (!payload) return;
    const exp = payload.exp as number | undefined;
    if (exp) {
      const msUntilExpiry = exp * 1000 - Date.now();
      if (msUntilExpiry <= 0) {
        localStorage.removeItem('access_token');
        localStorage.removeItem('refresh_token');
        setState({ isAuthenticated: false, userEmail: null, userRole: null });
      }
    }
  }, []);

  const login = useCallback(async (data: LoginRequest) => {
    const tokens = await apiLogin(data);
    localStorage.setItem('access_token', tokens.access_token);
    localStorage.setItem('refresh_token', tokens.refresh_token);
    const payload = parseJwtPayload(tokens.access_token);
    setState({
      isAuthenticated: true,
      userEmail: (payload?.email as string) ?? null,
      userRole: (payload?.role as string) ?? null,
    });
  }, []);

  const register = useCallback(async (data: RegisterRequest) => {
    const tokens = await apiRegister(data);
    localStorage.setItem('access_token', tokens.access_token);
    localStorage.setItem('refresh_token', tokens.refresh_token);
    const payload = parseJwtPayload(tokens.access_token);
    setState({
      isAuthenticated: true,
      userEmail: (payload?.email as string) ?? null,
      userRole: (payload?.role as string) ?? null,
    });
  }, []);

  const logout = useCallback(() => {
    localStorage.removeItem('access_token');
    localStorage.removeItem('refresh_token');
    setState({ isAuthenticated: false, userEmail: null, userRole: null });
  }, []);

  return (
    <AuthContext.Provider value={{ ...state, login, register, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return ctx;
}

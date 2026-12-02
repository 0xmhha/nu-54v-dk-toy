import { useEffect, useState } from "react";
import { apiFetch } from "./api";
import { rememberTokens, type BranchToken } from "./money";

export type BranchScope = {
  id: string;
  label: string;
  timezone: string;
  capabilities: string[];
  // Present for a finance branch that names its token.
  asset?: string;
  token?: BranchToken;
  /** True only when normalized from opsd --dev standalone scope responses. */
  devMode?: true;
};

type RawScopeRow = Omit<Partial<BranchScope>, "asset"> & {
  branch?: string;
  role?: string;
  asset?: string | { address?: string; symbol?: string; decimals?: number; chainId?: number };
};

function normalizeScope(row: RawScopeRow): BranchScope | undefined {
  const id = typeof row.id === "string" && row.id ? row.id : typeof row.branch === "string" ? row.branch : "";
  if (!id) return undefined;
  const isDevShape = !row.id && typeof row.branch === "string";
  const assetAddr = typeof row.asset === "string" ? row.asset : row.asset?.address;
  const derivedToken: BranchToken | undefined =
    row.token ??
    (typeof row.asset === "object" && row.asset && typeof row.asset.symbol === "string" && typeof row.asset.decimals === "number"
      ? { name: row.asset.symbol, symbol: row.asset.symbol, label: row.asset.symbol, decimals: row.asset.decimals }
      : undefined);
  return {
    id,
    label: typeof row.label === "string" && row.label ? row.label : id,
    timezone: typeof row.timezone === "string" && row.timezone ? row.timezone : "Asia/Seoul",
    capabilities: Array.isArray(row.capabilities)
      ? row.capabilities
      : isDevShape
        ? ["catalog", "rental_manage", "exchange_ops", "support_ops"]
        : [],
    ...(assetAddr ? { asset: assetAddr } : {}),
    ...(derivedToken ? { token: derivedToken } : {}),
    ...(isDevShape ? { devMode: true as const } : {}),
  };
}

export type BranchAccess = "loading" | "ready" | "failed";

export function useAuthorizedBranches(audience: "operator" | "finance", enabled = true) {
  return useBranchAccess(audience, enabled).branches;
}

/** The same scopes, with whether they were read, so a page can tell no access from no reply. */
export function useBranchAccess(audience: "operator" | "finance", enabled = true) {
  const [branches, setBranches] = useState<BranchScope[]>([]);
  const [access, setAccess] = useState<BranchAccess>(enabled ? "loading" : "ready");
  useEffect(() => {
    if (!enabled) {
      setBranches([]);
      setAccess("ready");
      return;
    }
    const stop = new AbortController();
    setBranches([]);
    setAccess("loading");
    apiFetch(
      audience === "operator" ? "/v2/operations/scopes" : "/v2/finance/scopes",
      { signal: stop.signal }
    )
      .then((response) => {
        // 404 is the normal answer for an account without this kind of access.
        if (response.status !== 404 && !response.ok) throw new Error("SCOPES");
        return response.ok ? response.json() : [];
      })
      .then((rows: RawScopeRow[]) => {
        if (stop.signal.aborted) return;
        const normalized = Array.isArray(rows)
          ? rows.map(normalizeScope).filter((item): item is BranchScope => Boolean(item))
          : [];
        rememberTokens(normalized);
        setBranches(normalized);
        setAccess("ready");
      })
      .catch(() => {
        if (stop.signal.aborted) return;
        setBranches([]);
        setAccess("failed");
      });
    return () => stop.abort();
  }, [audience, enabled]);
  return { branches, access };
}

export function BranchPicker({
  branches,
  value,
  change,
  disabled,
}: {
  branches: BranchScope[];
  value: string;
  change: (value: string) => void;
  disabled: boolean;
}) {
  return (
    <>
      <label>
        담당 지점
        <select
          value={branches.some((row) => row.id === value) ? value : ""}
          disabled={disabled}
          onChange={(event) => change(event.target.value)}
        >
          <option value="">담당 지점 선택</option>
          {branches.map((row) => (
            <option key={row.id} value={row.id}>
              {row.label} · {row.timezone}
            </option>
          ))}
        </select>
      </label>
      <details>
        <summary>지점 참조로 진단</summary>
        <label>
          지점 참조
          <input
            disabled={disabled}
            value={value}
            maxLength={36}
            onChange={(event) => change(event.target.value)}
            autoComplete="off"
          />
        </label>
      </details>
    </>
  );
}

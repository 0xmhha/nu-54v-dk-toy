import {Linking, Platform} from 'react-native';

export type ExternalMapProvider = 'naver' | 'kakao' | 'google' | 'apple';

export type ExternalMapDestination = {
  name: string;
  latitude: number;
  longitude: number;
  address?: string;
};

export type ExternalMapLink = {
  provider: ExternalMapProvider;
  label: string;
  nativeUrl: string;
  webFallbackUrl: string;
};

export type ExternalLinkOpener = {
  openURL(url: string): Promise<unknown>;
};

export type ExternalNavResult =
  | {ok: true; usedFallback: boolean; url: string}
  | {ok: false; reason: 'invalid_destination' | 'open_failed'};

const NAVER_APP_NAME = 'com.nu54renter';

function hasValidCoordinates(dest: ExternalMapDestination): boolean {
  return (
    typeof dest.latitude === 'number' &&
    Number.isFinite(dest.latitude) &&
    dest.latitude >= -90 &&
    dest.latitude <= 90 &&
    typeof dest.longitude === 'number' &&
    Number.isFinite(dest.longitude) &&
    dest.longitude >= -180 &&
    dest.longitude <= 180
  );
}

/**
 * Builds native deep-link + safe HTTPS web fallback URL for a single external map provider.
 * Privacy invariant: uses ONLY the public destination coordinates & name — never user GPS or PII.
 */
export function buildExternalMapLink(
  provider: ExternalMapProvider,
  dest: ExternalMapDestination,
): ExternalMapLink | undefined {
  if (!hasValidCoordinates(dest)) return undefined;
  const lat = dest.latitude.toFixed(6);
  const lng = dest.longitude.toFixed(6);
  const safeName = dest.name.trim() || dest.address?.trim() || 'Destination';
  const encName = encodeURIComponent(safeName);

  switch (provider) {
    case 'naver':
      return {
        provider: 'naver',
        label: '네이버지도',
        nativeUrl: `nmap://place?lat=${lat}&lng=${lng}&name=${encName}&appname=${NAVER_APP_NAME}`,
        webFallbackUrl: `https://map.naver.com/v5/search/${encName}`,
      };
    case 'kakao':
      return {
        provider: 'kakao',
        label: '카카오맵',
        nativeUrl: `kakaomap://look?p=${lat},${lng}`,
        webFallbackUrl: `https://map.kakao.com/link/map/${encName},${lat},${lng}`,
      };
    case 'google': {
      const url = `https://maps.google.com/?daddr=${lat},${lng}&q=${encName}`;
      return {
        provider: 'google',
        label: 'Google Maps',
        nativeUrl: url,
        webFallbackUrl: url,
      };
    }
    case 'apple': {
      const url = `https://maps.apple.com/?daddr=${lat},${lng}&q=${encName}`;
      return {
        provider: 'apple',
        label: 'Apple Maps',
        nativeUrl: url,
        webFallbackUrl: url,
      };
    }
  }
}

/** Builds platform-appropriate 1-tap external navigation links (Naver, Kakao, Apple/Google). */
export function buildExternalMapLinks(
  dest: ExternalMapDestination,
  os: string = Platform.OS,
): ExternalMapLink[] {
  if (!hasValidCoordinates(dest)) return [];
  const providers: ExternalMapProvider[] =
    os === 'ios' ? ['naver', 'kakao', 'apple', 'google'] : ['naver', 'kakao', 'google'];
  const links: ExternalMapLink[] = [];
  for (const provider of providers) {
    const link = buildExternalMapLink(provider, dest);
    if (link) links.push(link);
  }
  return links;
}

/**
 * Attempts to open the native navigation app scheme first, falling back seamlessly to a safe HTTPS
 * web URL if the native map app is not installed on the device/emulator.
 */
export async function openExternalNavigation(
  provider: ExternalMapProvider,
  destination: ExternalMapDestination,
  opener: ExternalLinkOpener = Linking,
): Promise<ExternalNavResult> {
  const link = buildExternalMapLink(provider, destination);
  if (!link) {
    return {ok: false, reason: 'invalid_destination'};
  }
  try {
    await opener.openURL(link.nativeUrl);
    return {ok: true, usedFallback: false, url: link.nativeUrl};
  } catch {
    if (link.webFallbackUrl !== link.nativeUrl) {
      try {
        await opener.openURL(link.webFallbackUrl);
        return {ok: true, usedFallback: true, url: link.webFallbackUrl};
      } catch {
        return {ok: false, reason: 'open_failed'};
      }
    }
    return {ok: false, reason: 'open_failed'};
  }
}

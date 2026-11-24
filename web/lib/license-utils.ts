import type { LicenseEvent } from "./api";
import { displayLicense } from "./api";

export function licenseLabel(event: LicenseEvent): string {
  return displayLicense(event.spdx_id, event.matched_license);
}

export function getPreviousLicenses(events: LicenseEvent[]): string[] {
  if (events.length < 2) return [];

  const current = licenseLabel(events[0]);
  const previous: string[] = [];
  const seen = new Set<string>([current]);

  for (let i = 1; i < events.length; i++) {
    const label = licenseLabel(events[i]);
    if (label === "Unknown license" || seen.has(label)) continue;
    previous.push(label);
    seen.add(label);
  }

  return previous;
}

export function isLicenseTransition(
  events: LicenseEvent[],
  index: number
): { changed: boolean; from?: string; to?: string } {
  if (index >= events.length - 1) return { changed: false };

  const from = licenseLabel(events[index + 1]);
  const to = licenseLabel(events[index]);

  if (from === to || to === "Unknown license") {
    return { changed: false };
  }

  return { changed: true, from, to };
}

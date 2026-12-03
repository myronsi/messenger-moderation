export const QUEUE_PATH = '/queue';

export const accountPath = (id: string) => `/users/${encodeURIComponent(id)}`;

export const CASES_PATH = '/cases';

export const PACKS_PATH = '/packs';

export const packPath = (kind: string, id: string) => `/packs/${encodeURIComponent(kind)}/${encodeURIComponent(id)}`;

export const CONTENT_REPORTS_PATH = '/content-reports';

export const contentReportPath = (id: string) => `/content-reports/${encodeURIComponent(id)}`;

export const CHANNELS_PATH = '/channels';

export const channelPath = (id: string) => `/channels/${encodeURIComponent(id)}`;

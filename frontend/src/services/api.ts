/**
 * Centralized API service for all HTTP requests
 * All API calls to the backend server should go through this service
 */

import router from "../router";
import { clearJwt, getJwt } from "../utils";

// Helper function to get auth headers
const getAuthHeaders = () => ({
    "Content-Type": "application/json",
    Authorization: `Bearer ${getJwt()}`,
});

// Clears the session and sends the user to the login page on 401
const handleUnauthorized = (response: Response) => {
    if (response.status !== 401) return;
    clearJwt();
    if (router.currentRoute.value.path !== "/login") {
        router.push("/login");
    }
};

// Helper function to make authenticated GET requests
const authenticatedFetch = async <T>(
    endpoint: string,
    method = "GET",
    body?: Record<string, unknown>,
): Promise<T> => {
    const response = await fetch(Config.serverURL + endpoint, {
        method,
        headers: getAuthHeaders(),
        ...(body && { body: JSON.stringify(body) }),
    });
    handleUnauthorized(response);
    if (!response.ok) {
        throw new Error(`API error: ${response.status} ${response.statusText}`);
    }
    return response.json() as Promise<T>;
};

// ============= Authentication APIs =============

export const login = async (username: string, password: string) => {
    const response = await fetch(`${Config.serverURL}login`, {
        method: "POST",
        headers: {
            "Content-Type": "application/json",
        },
        body: JSON.stringify({ username, password }),
    });
    return response;
};

// ============= Tag Value APIs =============

export const getTags = async (): Promise<Tag[]> => {
    return authenticatedFetch<Tag[]>(`getTags`);
};

export const getLatestTagValueFloat = async (tagId: number | string): Promise<TagValueFloat> => {
    return authenticatedFetch<TagValueFloat>(`latestTagValueFloat/${tagId}`);
};

export const getTagValueFloatHistory =async (tagId: number | string, count: number, offset = 0): Promise<TagValueFloat[]> => {
    return authenticatedFetch<TagValueFloat[]>(`tagValueFloatHistory/${tagId}?count=${count}&offset=${offset}`);
};

export const getTagValueBooleanHistory = async (tagId: number | string, count: number, offset = 0): Promise<TagValueBoolean[]> => {
    return authenticatedFetch<TagValueBoolean[]>(`tagValueBooleanHistory/${tagId}?count=${count}&offset=${offset}`);
};

export const getTagValueFloat = async (
    tagId: number | string,
    startDate: string,
    endDate: string
): Promise<TagValueFloat[]> => {
    return authenticatedFetch<TagValueFloat[]>(
        `tagValueFloatRange/${tagId}?timestampBegin=${encodeURIComponent(startDate)}&timestampEnd=${encodeURIComponent(endDate)}`
    );
};

export const getTagValueFloatTimeSeries = async (
    tagId: number | string,
    startDate: string,
    endDate: string,
    interval: number
): Promise<TagValueTimeSeries[]> => {
    return authenticatedFetch<TagValueTimeSeries[]>(`tagValueFloatTimeSeries/${tagId}/${startDate}/${endDate}/${interval}`);
};

export const getLatestTagValueLocation = async (tagId: number | string): Promise<TagValueLocation> => {
    return authenticatedFetch<TagValueLocation>(`latestTagValueLocation/${tagId}`);
};

export const getTagValueLocationHistory = async (tagId: number | string, count: number, offset = 0): Promise<TagValueLocation[]> => {
    return authenticatedFetch<TagValueLocation[]>(`tagValueLocationHistory/${tagId}?count=${count}&offset=${offset}`);
};

export const getTagValueLocation = async (
    tagId: number | string,
    startDate: string,
    endDate: string
): Promise<TagValueLocation[]> => {
    return authenticatedFetch<TagValueLocation[]>(`tagValueLocationRange/${tagId}?${new URLSearchParams({ startDate, endDate })}`);
};

// ============= Power Consumption APIs =============

export const getPowerConsumption = async (
    tagId: number | string,
    startDate: string,
    endDate: string
): Promise<number> => {
    return authenticatedFetch<number>(
        `powerConsumption/${tagId}?timestampBegin=${encodeURIComponent(startDate)}&timestampEnd=${encodeURIComponent(endDate)}`
    );
};

// ============= Power Consumption Near Timestamp APIs =============

export const getPowerConsumptionNearTimestamp = async (
    timestamp: string
): Promise<PowerConsumptionNearTimestamp[]> => {
    return authenticatedFetch<PowerConsumptionNearTimestamp[]>(`powerConsumptionNearTimestamp/${timestamp}`);
};

// ============= Server APIs =============

export const getServerVersion = async (): Promise<string> => {
    const response = await fetch(Config.serverURL);
    if (!response.ok) {
        throw new Error(`API error: ${response.status} ${response.statusText}`);
    }
    const text = await response.text();
    return text.match(/v([\d.]+)/)?.[1] ?? text;
};

// ============= Weather APIs =============

export interface WeatherForecastPeriod {
    time: string;
    periodHours: number;
    temperature: number;
    windSpeed: number;
    windDirection: string;
    precipitationProbability: number | null;
    weatherTypeId: number;
}

export interface WeatherLocation {
    district: string;
    local: string;
    globalIdLocal: number;
    latitude: number;
    longitude: number;
    idAreaAviso: string;
}

export interface WeatherDailyForecast {
    date: string;
    temperatureMin: number;
    temperatureMax: number;
    precipitationProbability: number;
    weatherTypeId: number;
    windDirection: string;
}

export interface WeatherHourly24 {
    entries: WeatherForecastPeriod[];
    temperatureMin: number;
    temperatureMax: number;
}

export interface WeatherResponse {
    sourceUrl: string;
    location: WeatherLocation;
    daily10: WeatherDailyForecast[];
    hourly24: WeatherHourly24;
    lastUpdated: string;
}

export const getWeather = async (): Promise<WeatherResponse> => {
    return authenticatedFetch<WeatherResponse>("weather/ipma");
};

// ============= Thermostat APIs =============

export const setTargetTemperature = async (deviceId: number, temperature: number) => {
    return authenticatedFetch<{ message: string }>(`devices/${deviceId}/targetTemperature`, "POST", { temperature });
};

// ============= Device and Automation APIs =============

export interface Device {
    id: number;
    name: string;
    url: string;
}

/** Only the fields the dashboard uses; see AutomationNode in the backend for the others */
export interface AutomationNode {
    id: string;
    type: string;
    cron?: string;
    /** Instead of cron: runs once on this date */
    at?: string;
    method?: string;
    url?: string;
    body?: string;
    headers?: Record<string, string>;
    ui?: { position: { x: number; y: number } };
}

export interface Automation {
    id: number;
    name: string;
    enabled: boolean;
    graph: {
        nodes: AutomationNode[];
        edges: { from: string; to: string }[];
    };
}

export const getDevices = async (): Promise<Device[]> => {
    return authenticatedFetch<Device[]>("getDevices");
};

export const getAutomations = async (): Promise<Automation[]> => {
    return authenticatedFetch<Automation[]>("automations");
};

export const createAutomation = async (automation: Omit<Automation, "id">) => {
    return authenticatedFetch<Automation>("automations", "POST", automation);
};

export const updateAutomation = async (id: number, automation: Omit<Automation, "id">) => {
    return authenticatedFetch<Automation>(`automations/${id}`, "PUT", automation);
};

export const deleteAutomation = async (id: number) => {
    return authenticatedFetch<{ message: string }>(`automations/${id}`, "DELETE");
};

// ============= Helper Types =============

export interface Tag {
    id: number;
    name: string;
    type: string;
    valueType: string;
    valueStorage: string;
    config: any;
    deviceId: number;
    periodicityCount: number;
    expiresIn: number;
    enabled: boolean;
    latestValue: TagValueFloat | TagValueBoolean | TagValueLocation;
    displayIn: string[];
}

export interface TagValueFloat {
    value: number;
    time: string;
    timestamp?: string;
}

export interface TagValueLocation {
    id: number;
    tagId: number;
    latitude: number;
    longitude: number;
    accuracy: number | null;
    altitude: number | null;
    speed: number | null;
    time: string;
}

export interface TagValueBoolean {
    value: boolean;
    time: string;
}

export interface TagValueTimeSeries {
    bucket: string;
    avg_value: number;
    min_value: number;
    max_value: number;
}


export interface PowerConsumptionNearTimestamp {
    tag: Tag;
    value: number | null;
    time: string;
}


import axios from "axios";
import { getErrorMessage } from "../utils/getErrorMessage";

export const apiClient = axios.create({
    baseURL: import.meta.env.VITE_API_URL,
    timeout: 10000,
});

apiClient.interceptors.request.use((config) => {
    if (import.meta.env.DEV) {
        console.log(`[Request] ${config.method?.toUpperCase()} ${config.url}`);
    }
    return config;
});

apiClient.interceptors.response.use(
    (response) => {
        if (import.meta.env.DEV) {
            console.log(`[Response] ${response.status} ${response.config.url}`);
        }
        return response;
    },
    (error) => {
        console.error(`[Error] ${getErrorMessage(error)}`);
        return Promise.reject(error);
    })
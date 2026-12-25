import { getPaymentAttempt } from "@/lib/gateway/payment";
import { requestCache } from "@/lib/requestCache";

export const loadAttempt = requestCache(getPaymentAttempt);

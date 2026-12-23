import type { ServiceType } from "@bufbuild/protobuf";
import {
  type PromiseClient,
  type Transport,
  createPromiseClient,
} from "@connectrpc/connect";

export type ServiceClients<S extends Record<string, ServiceType>> = {
  [K in keyof S]: PromiseClient<S[K]>;
};

export function createClients<S extends Record<string, ServiceType>>(
  services: S,
  transport: Transport,
): ServiceClients<S> {
  const clients = {} as ServiceClients<S>;
  for (const name of Object.keys(services) as (keyof S)[]) {
    clients[name] = createPromiseClient(services[name], transport);
  }
  return clients;
}

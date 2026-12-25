// Resource types mirror the persisted snapshot models in pkg/types.

export interface PodInfo {
  name: string;
  namespace: string;
  phase: string;
  nodeName: string;
  restartCount: number;
  ready: boolean;
  startTime: string;
}

export interface EventInfo {
  clusterId: string;
  namespace: string;
  reason: string;
  message: string;
  type: string;
  /** Kind and name, such as "Pod/api-1". Missing from hubs that did not keep it. */
  involvedObject?: string;
  count: number;
  lastTimestamp: string;
}

export interface ServicePort {
  name: string;
  port: number;
  targetPort: number;
  protocol: string;
}

export interface ServiceInfo {
  name: string;
  namespace: string;
  type: string;
  clusterIP: string;
  ports: ServicePort[];
  age: string;
}

export interface DeploymentInfo {
  name: string;
  namespace: string;
  readyReplicas: number;
  desiredReplicas: number;
  updatedReplicas: number;
  availableReplicas: number;
  age: string;
}

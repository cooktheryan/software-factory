import { PageSection, Title, Card, CardBody, CardTitle, Grid, GridItem, Content, Alert, Button, Bullseye, EmptyState } from '@patternfly/react-core'
import { Link } from 'react-router'

export function OverviewPage() {
  return (
    <>
      <PageSection>
        <Title headingLevel="h1">Overview</Title>
        <Content component="p">Software Factory — Kubernetes-native Open Factory Spec designer with Pipelines parity.</Content>
      </PageSection>

      <PageSection>
        <Card>
          <CardTitle>Getting started resources</CardTitle>
          <CardBody>
            <Grid hasGutter>
              <GridItem span={4}>
                <Content component="h3">Set up your factory</Content>
                <Content component="p">Upload a factory.yaml tree and see the Blueprint DAG render instantly.</Content>
                <Button component={(p: unknown) => <Link to="/factories/import" {...(p as object)} /> as never} variant="primary">Import Factory</Button>
              </GridItem>
              <GridItem span={4}>
                <Content component="h3">Build with guided documentation</Content>
                <Content component="p">Follow the Open Factory Spec to define workers, runners, and stages.</Content>
                <Button variant="link" component="a" href="https://github.com/warpdotdev/open-factory-spec" target="_blank">Open Factory Spec →</Button>
              </GridItem>
              <GridItem span={4}>
                <Content component="h3">Explore examples</Content>
                <Content component="p">Browse Warp factory examples for proven blueprints.</Content>
                <Button variant="link" component="a" href="https://github.com/warpdotdev/warp-factory-examples" target="_blank">Factory examples →</Button>
              </GridItem>
            </Grid>
          </CardBody>
        </Card>
      </PageSection>

      <PageSection>
        <Grid hasGutter>
          <GridItem span={4}>
            <Card>
              <CardTitle>Details</CardTitle>
              <CardBody>
                <Content component="p"><strong>Cluster</strong>: api.emerg.pcbk.p1.openshiftapps.com</Content>
                <Content component="p"><strong>Namespace</strong>: software-factory</Content>
                <Content component="p"><strong>CRD</strong>: factories.factory.openfactory.dev v1alpha1</Content>
                <Content component="p"><strong>Version</strong>: 0.1.0 (MVP)</Content>
              </CardBody>
            </Card>
          </GridItem>
          <GridItem span={4}>
            <Card>
              <CardTitle>Status</CardTitle>
              <CardBody>
                <Alert variant="success" isInline title="Operator not yet deployed — UI runs in mock mode">Deploy with deploy/deploy.sh to connect to the cluster.</Alert>
              </CardBody>
            </Card>
          </GridItem>
          <GridItem span={4}>
            <Card>
              <CardTitle>Activity</CardTitle>
              <CardBody>
                <Bullseye><EmptyState headingLevel="h4" titleText="No recent activity" /></Bullseye>
              </CardBody>
            </Card>
          </GridItem>
        </Grid>
      </PageSection>
    </>
  )
}

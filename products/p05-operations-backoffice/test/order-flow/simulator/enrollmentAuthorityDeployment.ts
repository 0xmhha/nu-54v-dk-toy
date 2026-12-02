// What scripts/simulate_user_app.py's bundler binds in the place of the app's enrollmentAuthorityDeployment.ts: the point
// of the simulation's own test authority, whose key signs the board document stand-in (../app/boardDocument.ts). Only
// metro.config.js in this directory puts it into a bundle; boardDocument.test.ts holds it against that key.
export const approvedEnrollmentAuthorities: readonly string[] | undefined = [
  '045064e51f32618564a8c7c2bed3104d3435c8f559973ed4ba14aa7ce9649d26df27c99ce1c04a329b32cdc831ea4362db2b64e3be373c9b6c7242b839c0d85a08',
];

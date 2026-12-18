import { describe, it, expect } from 'vitest'
import { fmtHM, fmtSignedHM, minutesToHours, hoursToMinutes, diffClass, fmtKm, minutesToDays, distanceUnit, distanceKey } from './timeOverviewFormat'

describe('timeOverviewFormat', () => {
  it('formats minutes as h:mm', () => {
    expect(fmtHM(0)).toBe('0:00')
    expect(fmtHM(90)).toBe('1:30')
    expect(fmtHM(65)).toBe('1:05')
    expect(fmtHM(-45)).toBe('-0:45')
    expect(fmtHM(12000)).toBe('200:00')
    expect(fmtHM(undefined)).toBe('0:00')
  })
  it('always signs differences', () => {
    expect(fmtSignedHM(90)).toBe('+1:30')
    expect(fmtSignedHM(-90)).toBe('-1:30')
    expect(fmtSignedHM(0)).toBe('0:00')
  })
  it('converts to decimal hours and back', () => {
    expect(minutesToHours(90)).toBe(1.5)
    expect(minutesToHours(100)).toBe(1.67)
    expect(hoursToMinutes('1,5')).toBe(90)
    expect(hoursToMinutes(8)).toBe(480)
    expect(hoursToMinutes('x')).toBe(0)
  })
  it('classifies differences', () => {
    expect(diffClass(5)).toBe('diff-pos')
    expect(diffClass(-5)).toBe('diff-neg')
    expect(diffClass(0)).toBe('diff-zero')
  })
  it('rounds kilometres', () => {
    expect(fmtKm(12.345)).toBe('12.3')
    expect(fmtKm(null)).toBe('0')
  })

  it('converts minutes to days of the norm length', () => {
    expect(minutesToDays(480, 480)).toBe(1)
    expect(minutesToDays(8640, 480)).toBe(18)
    expect(minutesToDays(720, 480)).toBe(1.5)
    expect(minutesToDays(3000, 432)).toBe(6.94) // a 36-hour week has 7:12 days
    expect(minutesToDays(480, 0)).toBe(0)
    expect(minutesToDays(undefined, 480)).toBe(0)
  })
})

describe('distance unit', () => {
  it('maps the user preference to a unit label', () => {
    expect(distanceUnit('miles')).toBe('mi')
    expect(distanceUnit('mi')).toBe('mi')
    expect(distanceUnit('km')).toBe('km')
    expect(distanceUnit(undefined)).toBe('km')
  })

  it('picks the miles wording only where the unit is a word', () => {
    expect(distanceKey('kilometres', 'mi')).toBe('timeOverview.miles')
    expect(distanceKey('kilometres', 'km')).toBe('timeOverview.kilometres')
    expect(distanceKey('odometer_title', 'mi')).toBe('timeOverview.odometer_title_mi')
    expect(distanceKey('odometer_title', 'km')).toBe('timeOverview.odometer_title')
    expect(distanceKey('odometer_total', 'mi')).toBe('timeOverview.odometer_total')
  })
})

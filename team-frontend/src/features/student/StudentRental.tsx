"use client";

import { useState } from "react";

import type { ViewListing } from "@/lib/gateway/listings";
import { StudentRentalView } from "./StudentRentalView";

export function StudentRental({
  initialListings,
}: {
  initialListings: ViewListing[];
}) {
  const [selectedCampus, setSelectedCampus] = useState<string>("");
  const [roomType, setRoomType] = useState<string>("all");
  const [calcRoomPrice, setCalcRoomPrice] = useState<number>(2800000);
  const [calcElectricity, setCalcElectricity] = useState<number>(40);
  const [calcElecPrice] = useState<number>(3800);
  const [calcWater, setCalcWater] = useState<number>(3);
  const [calcWaterPrice] = useState<number>(25000);
  const [calcWifi, setCalcWifi] = useState<number>(50000);
  const [calcParking, setCalcParking] = useState<number>(100000);
  const [calcRoommates, setCalcRoommates] = useState<number>(2);

  return (
    <StudentRentalView
      initialListings={initialListings}
      selectedCampus={selectedCampus}
      onSelectedCampusChange={setSelectedCampus}
      roomType={roomType}
      onRoomTypeChange={setRoomType}
      calcRoomPrice={calcRoomPrice}
      onCalcRoomPriceChange={setCalcRoomPrice}
      calcElectricity={calcElectricity}
      onCalcElectricityChange={setCalcElectricity}
      calcElecPrice={calcElecPrice}
      calcWater={calcWater}
      onCalcWaterChange={setCalcWater}
      calcWaterPrice={calcWaterPrice}
      calcWifi={calcWifi}
      onCalcWifiChange={setCalcWifi}
      calcParking={calcParking}
      onCalcParkingChange={setCalcParking}
      calcRoommates={calcRoommates}
      onCalcRoommatesChange={setCalcRoommates}
    />
  );
}
